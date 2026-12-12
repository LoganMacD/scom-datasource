package scom

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// InstanceFilter scopes an instance search to a class and/or a group.
// At least one of ClassID/GroupID is expected to be set by the query editor,
// but both are optional here so the same code path can serve a plain
// text-only browse if neither is chosen yet.
type InstanceFilter struct {
	ClassID string
	GroupID string
	Search  string
}

// scopeJoins builds the class/group scoping joins shared by SearchInstances
// (capped, search-filtered, for the picker) and ResolveInstanceIDs
// (uncapped, for query execution). Class scoping includes subclasses via
// dbo.DerivedManagedTypes (matching how groups.go resolves the class
// hierarchy); group scoping follows dbo.Relationship membership rows for the
// chosen group.
func scopeJoins(classID, groupID string) (string, []any) {
	var b strings.Builder
	var args []any

	if classID != "" {
		b.WriteString(`
INNER JOIN dbo.DerivedManagedTypes dmt ON bme.BaseManagedTypeId = dmt.DerivedTypeId
	AND dmt.BaseTypeId = @classId`)
		args = append(args, sql.Named("classId", classID))
	}

	if groupID != "" {
		b.WriteString(`
INNER JOIN dbo.Relationship rel ON rel.TargetEntityId = bme.BaseManagedEntityId
	AND rel.SourceEntityId = @groupId
	AND rel.IsDeleted = 0`)
		args = append(args, sql.Named("groupId", groupID))
	}

	return b.String(), args
}

// entityQualifierSQL is what tells apart managed entities that share a display
// name, such as every computer's "C:" disk or every SQL instance's "master"
// database: the entity's Path, the chain of hosts above it that the SCOM
// console shows in its Path column ("server01.example.test" for a disk,
// "server01.example.test.MSSQLSERVER" for a database).
//
// A top-level entity has no Path. Its Name is used instead when that says
// something the display name doesn't, e.g. a SQL DB engine shown as
// "SERVER01\MSSQLSERVER" whose Name carries the full domain name, so test and
// production servers with the same short name differ. Names that are GUIDs
// (management servers, pool watchers, data sets, connectors) would only be
// noise and are left out. A qualifier that only repeats the display name (a
// computer's health service has its computer's name as both) is dropped too.
// NULL when there's nothing to add.
//
// alias is a fixed table alias (bme in the Operational DB, me in the Data
// Warehouse: both have Path, Name and DisplayName), never user input.
func entityQualifierSQL(alias string) string {
	return fmt.Sprintf(`NULLIF(COALESCE(NULLIF(%[1]s.Path, N''),
		CASE WHEN TRY_CONVERT(uniqueidentifier, %[1]s.Name) IS NULL THEN %[1]s.Name END), %[1]s.DisplayName)`, alias)
}

// SearchInstances backs the /instances resource endpoint. Each option's
// description is its qualifier (see entityQualifierSQL), so same-named
// instances can be told apart, and the search matches the qualifier too:
// typing a server's name finds the disks or databases it hosts.
func SearchInstances(ctx context.Context, db *sql.DB, f InstanceFilter) ([]Option, error) {
	query, args := searchInstancesQuery(f)
	return runDescribedOptionsQuery(ctx, db, query, args)
}

// searchInstancesQuery is SearchInstances' query: the first defaultSearchLimit
// matches by name, then qualifier, then id, so same-named instances keep a
// stable order. The scope is filtered with EXISTS (scopeFilters), which can't
// repeat a row, so there's no DISTINCT and SQL Server only has to keep the top
// rows rather than sort every match. The qualifier is computed once, in the
// CROSS APPLY. An empty search (the picker opening) adds no condition.
func searchInstancesQuery(f InstanceFilter) (string, []any) {
	filters, args := scopeFilters(f.ClassID, f.GroupID)
	if f.Search != "" {
		filters += `
	AND (bme.DisplayName LIKE @search ESCAPE '\' OR q.Qualifier LIKE @search ESCAPE '\')`
		args = append(args, sql.Named("search", searchLikePattern(f.Search)))
	}
	return instanceOptionsQuery(defaultSearchLimit, filters), args
}

// instanceOptionsQuery selects the first limit instances matching filters
// (conditions on bme and q.Qualifier, each starting with AND) as
// (Id, DisplayName, Qualifier). limit is a constant, never input.
func instanceOptionsQuery(limit int, filters string) string {
	return fmt.Sprintf(`
SELECT TOP (%d) CONVERT(varchar(64), bme.BaseManagedEntityId) AS Id, bme.DisplayName, q.Qualifier
FROM dbo.BaseManagedEntity bme
CROSS APPLY (SELECT %s AS Qualifier) q
WHERE bme.IsDeleted = 0%s
ORDER BY bme.DisplayName, q.Qualifier, bme.BaseManagedEntityId`, limit, entityQualifierSQL("bme"), filters)
}

// scopeFilters is scopeJoins as EXISTS conditions on bme, for queries that
// list instances rather than join through them: a group can relate to the
// same member more than once, and a join would list that member once per
// relationship, where EXISTS can't repeat it.
func scopeFilters(classID, groupID string) (string, []any) {
	var b strings.Builder
	var args []any
	if classID != "" {
		b.WriteString(`
	AND EXISTS (SELECT 1 FROM dbo.DerivedManagedTypes dmt WHERE dmt.DerivedTypeId = bme.BaseManagedTypeId AND dmt.BaseTypeId = @classId)`)
		args = append(args, sql.Named("classId", classID))
	}
	if groupID != "" {
		b.WriteString(`
	AND EXISTS (SELECT 1 FROM dbo.Relationship rel WHERE rel.TargetEntityId = bme.BaseManagedEntityId AND rel.SourceEntityId = @groupId AND rel.IsDeleted = 0)`)
		args = append(args, sql.Named("groupId", groupID))
	}
	return b.String(), args
}

// runDescribedOptionsQuery is runOptionsQuery for a query that selects a
// third, nullable column: the option's description.
func runDescribedOptionsQuery(ctx context.Context, db *sql.DB, query string, args []any) ([]Option, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Option{}
	for rows.Next() {
		var opt Option
		var description sql.NullString
		if err := rows.Scan(&opt.Value, &opt.Label, &description); err != nil {
			return nil, err
		}
		opt.Description = description.String
		out = append(out, opt)
	}
	return out, rows.Err()
}

// ResolveInstanceIDs returns every instance id in scope for a class and/or
// group, with no TOP cap and no free-text filter — unlike SearchInstances,
// which is deliberately capped for the picker UI. It backs query execution
// for the case where a class/group is chosen but no specific instances were
// picked: "no instances selected" then means "every instance in scope," not
// "no data." Returns (nil, nil) when neither classID nor groupID is set,
// since there's no scope to resolve "all instances" against.
func ResolveInstanceIDs(ctx context.Context, db *sql.DB, classID, groupID string) ([]string, error) {
	if classID == "" && groupID == "" {
		return nil, nil
	}

	query, args := resolveInstanceIDsQuery(classID, groupID)
	return queryStrings(ctx, db, query, args)
}

// resolveInstanceIDsQuery is ResolveInstanceIDs' query. DISTINCT because a
// group can relate to the same member through more than one relationship.
func resolveInstanceIDsQuery(classID, groupID string) (string, []any) {
	joins, args := scopeJoins(classID, groupID)
	return `
SELECT DISTINCT CONVERT(varchar(64), bme.BaseManagedEntityId)
FROM dbo.BaseManagedEntity bme` + joins + `
WHERE bme.IsDeleted = 0`, args
}

// variableValuesLimit caps how many instances a dashboard variable lists. A
// dropdown with more than this isn't usable, and the cap keeps one variable
// from pulling a whole huge class into the browser.
const variableValuesLimit = 10_000

// topScopeInstancesQuery lists the first limit instances in a class/group
// scope by display name: the counter pickers' sample (see
// CounterPickerSampleSize) and dashboard variable values. Sorted so the same
// scope always gives the same instances. limit is a constant, never input.
func topScopeInstancesQuery(classID, groupID string, limit int) (string, []any) {
	joins, args := scopeJoins(classID, groupID)
	return fmt.Sprintf(`
SELECT TOP (%d) CONVERT(varchar(64), x.BaseManagedEntityId) AS Id, x.DisplayName
FROM (
	SELECT DISTINCT bme.BaseManagedEntityId, bme.DisplayName
	FROM dbo.BaseManagedEntity bme%s
	WHERE bme.IsDeleted = 0
) x
ORDER BY x.DisplayName, x.BaseManagedEntityId`, limit, joins), args
}

// ListInstances returns up to variableValuesLimit instances in a class/group
// scope, for a dashboard variable. Each option's description is its qualifier
// (see entityQualifierSQL); the variable adds it to its text when asked to
// (SCOMVariableQuery.showPath), since a variable dropdown shows text only.
func ListInstances(ctx context.Context, db *sql.DB, classID, groupID string) ([]Option, error) {
	if classID == "" && groupID == "" {
		return []Option{}, nil
	}
	query, args := listInstancesQuery(classID, groupID, variableValuesLimit)
	return runDescribedOptionsQuery(ctx, db, query, args)
}

// listInstancesQuery lists the first limit instances in a class/group scope
// with their qualifiers, in instanceOptionsQuery's order (name, qualifier,
// id), so same-named instances sit together. Separate from
// topScopeInstancesQuery, whose order decides the counter pickers' sample.
func listInstancesQuery(classID, groupID string, limit int) (string, []any) {
	filters, args := scopeFilters(classID, groupID)
	return instanceOptionsQuery(limit, filters), args
}

// sampleInstanceIDs returns the first n instance ids in a class/group scope.
func sampleInstanceIDs(ctx context.Context, db *sql.DB, classID, groupID string, n int) ([]string, error) {
	query, args := topScopeInstancesQuery(classID, groupID, n)
	opts, err := runOptionsQuery(ctx, db, query, args)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(opts))
	for i, o := range opts {
		ids[i] = o.Value
	}
	return ids, nil
}
