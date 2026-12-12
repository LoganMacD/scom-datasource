package scom

import (
	"database/sql"
	"strings"
	"testing"
)

func TestScopeJoins(t *testing.T) {
	t.Run("neither class nor group", func(t *testing.T) {
		joins, args := scopeJoins("", "")
		if joins != "" || args != nil {
			t.Fatalf("got joins=%q args=%v, want empty", joins, args)
		}
	})

	t.Run("class only", func(t *testing.T) {
		joins, args := scopeJoins("class-1", "")
		if !strings.Contains(joins, "dbo.DerivedManagedTypes dmt") {
			t.Errorf("joins missing DerivedManagedTypes join: %s", joins)
		}
		if !strings.Contains(joins, "dmt.BaseTypeId = @classId") {
			t.Errorf("joins missing classId filter: %s", joins)
		}
		if strings.Contains(joins, "dbo.Relationship") {
			t.Errorf("joins should not include group join when groupID is empty: %s", joins)
		}
		if len(args) != 1 || args[0].(sql.NamedArg).Value != "class-1" {
			t.Errorf("got args=%v, want single classId named arg", args)
		}
	})

	t.Run("group only", func(t *testing.T) {
		joins, args := scopeJoins("", "group-1")
		if !strings.Contains(joins, "dbo.Relationship rel") {
			t.Errorf("joins missing Relationship join: %s", joins)
		}
		if !strings.Contains(joins, "rel.SourceEntityId = @groupId") {
			t.Errorf("joins missing groupId filter: %s", joins)
		}
		if !strings.Contains(joins, "rel.IsDeleted = 0") {
			t.Errorf("joins missing IsDeleted filter on relationship: %s", joins)
		}
		if len(args) != 1 || args[0].(sql.NamedArg).Value != "group-1" {
			t.Errorf("got args=%v, want single groupId named arg", args)
		}
	})

	t.Run("class and group, args in class-then-group order", func(t *testing.T) {
		joins, args := scopeJoins("class-1", "group-1")
		if !strings.Contains(joins, "dbo.DerivedManagedTypes") || !strings.Contains(joins, "dbo.Relationship") {
			t.Errorf("joins missing one of the two scoping joins: %s", joins)
		}
		if len(args) != 2 {
			t.Fatalf("got %d args, want 2", len(args))
		}
		if args[0].(sql.NamedArg).Name != "classId" || args[1].(sql.NamedArg).Name != "groupId" {
			t.Errorf("got args in wrong order: %v", args)
		}
	})
}

// A group can relate to the same member through more than one relationship.
func TestResolveInstanceIDsQueryIsDistinct(t *testing.T) {
	query, args := resolveInstanceIDsQuery("", "group-1")
	if !strings.Contains(query, "SELECT DISTINCT CONVERT(varchar(64), bme.BaseManagedEntityId)") {
		t.Errorf("query should return each instance once\nfull query:\n%s", query)
	}
	if len(args) != 1 {
		t.Errorf("got %d args, want 1", len(args))
	}
}

// The counter pickers' sample and variable values take a stable, sorted
// slice of the scope in SQL, rather than fetching the whole class first.
func TestTopScopeInstancesQuery(t *testing.T) {
	query, _ := topScopeInstancesQuery("class-1", "", CounterPickerSampleSize)
	for _, want := range []string{
		"SELECT TOP (10) CONVERT(varchar(64), x.BaseManagedEntityId) AS Id, x.DisplayName",
		"SELECT DISTINCT bme.BaseManagedEntityId, bme.DisplayName",
		"dmt.BaseTypeId = @classId",
		"WHERE bme.IsDeleted = 0",
		"ORDER BY x.DisplayName, x.BaseManagedEntityId",
	} {
		if !strings.Contains(query, want) {
			t.Errorf("query missing %q\nfull query:\n%s", want, query)
		}
	}
}

// Same-named instances (every computer's "C:" disk) are told apart by their
// path, or a top-level entity's non-GUID Name, and never by a repeat of the
// display name.
func TestEntityQualifierSQL(t *testing.T) {
	got := entityQualifierSQL("bme")
	for _, want := range []string{
		"NULLIF(COALESCE(NULLIF(bme.Path, N''),",
		"TRY_CONVERT(uniqueidentifier, bme.Name) IS NULL THEN bme.Name END), bme.DisplayName)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("qualifier missing %q\ngot:\n%s", want, got)
		}
	}
}

// The picker search returns each instance's qualifier as its description,
// matches the qualifier as well as the name, computes it once, and needs no
// DISTINCT because the scope is an EXISTS filter.
func TestSearchInstancesQuery(t *testing.T) {
	query, args := searchInstancesQuery(InstanceFilter{GroupID: "group-1", Search: "server01"})
	for _, want := range []string{
		"SELECT TOP (50) CONVERT(varchar(64), bme.BaseManagedEntityId) AS Id, bme.DisplayName, q.Qualifier",
		"CROSS APPLY (SELECT " + entityQualifierSQL("bme") + " AS Qualifier) q",
		"AND EXISTS (SELECT 1 FROM dbo.Relationship rel WHERE rel.TargetEntityId = bme.BaseManagedEntityId AND rel.SourceEntityId = @groupId AND rel.IsDeleted = 0)",
		"AND (bme.DisplayName LIKE @search ESCAPE '\\' OR q.Qualifier LIKE @search ESCAPE '\\')",
		"ORDER BY bme.DisplayName, q.Qualifier, bme.BaseManagedEntityId",
	} {
		if !strings.Contains(query, want) {
			t.Errorf("query missing %q\nfull query:\n%s", want, query)
		}
	}
	if strings.Contains(query, "DISTINCT") || strings.Contains(query, "JOIN") {
		t.Errorf("query should filter the scope with EXISTS, not join and de-duplicate\nfull query:\n%s", query)
	}
	if len(args) != 2 {
		t.Fatalf("got %d args, want groupId and search", len(args))
	}
	if search, ok := args[1].(sql.NamedArg); !ok || search.Name != "search" || search.Value != "%server01%" {
		t.Errorf("got search arg %#v, want %%server01%%", args[1])
	}
}

// Opening the picker searches for nothing: no search condition or argument.
func TestSearchInstancesQueryEmptySearch(t *testing.T) {
	query, args := searchInstancesQuery(InstanceFilter{ClassID: "class-1"})
	if strings.Contains(query, "@search") {
		t.Errorf("an empty search should add no condition\nfull query:\n%s", query)
	}
	if len(args) != 1 {
		t.Errorf("got %d args, want only classId", len(args))
	}
	if !strings.Contains(query, "AND EXISTS (SELECT 1 FROM dbo.DerivedManagedTypes dmt WHERE dmt.DerivedTypeId = bme.BaseManagedTypeId AND dmt.BaseTypeId = @classId)") {
		t.Errorf("query missing the class filter\nfull query:\n%s", query)
	}
}

// Dashboard variable values carry each instance's qualifier and sort same
// names by it; the counter pickers' sample query is left as it was.
func TestListInstancesQuery(t *testing.T) {
	query, args := listInstancesQuery("", "group-1", variableValuesLimit)
	for _, want := range []string{
		"SELECT TOP (10000) CONVERT(varchar(64), bme.BaseManagedEntityId) AS Id, bme.DisplayName, q.Qualifier",
		"CROSS APPLY (SELECT " + entityQualifierSQL("bme") + " AS Qualifier) q",
		"rel.SourceEntityId = @groupId",
		"ORDER BY bme.DisplayName, q.Qualifier, bme.BaseManagedEntityId",
	} {
		if !strings.Contains(query, want) {
			t.Errorf("query missing %q\nfull query:\n%s", want, query)
		}
	}
	if len(args) != 1 {
		t.Errorf("got %d args, want 1", len(args))
	}
	if sample, _ := topScopeInstancesQuery("", "group-1", CounterPickerSampleSize); strings.Contains(sample, "Qualifier") {
		t.Errorf("the counter pickers' sample query should not change\nfull query:\n%s", sample)
	}
}
