package scom

import (
	"context"
)

// groupListQuery lists every SCOM group: instances of System.Group and its
// subclasses, via dbo.DerivedManagedTypes, which expands the SCOM class
// hierarchy. Console-made groups derive from
// Microsoft.SystemCenter.InstanceGroup, but computer groups (All Windows
// Computers) derive from Microsoft.SystemCenter.ComputerGroup, and many
// management pack groups (MSSQL on Windows: DB Engine Group) derive from
// System.Group directly, so only System.Group covers them all. The list is
// cached and searched in memory (see SearchGroups).
const groupListQuery = `
SELECT
	CONVERT(varchar(64), bme.BaseManagedEntityId) AS Id,
	bme.DisplayName
FROM dbo.BaseManagedEntity bme
INNER JOIN dbo.DerivedManagedTypes dmt ON bme.BaseManagedTypeId = dmt.DerivedTypeId
INNER JOIN dbo.ManagedType mt ON dmt.BaseTypeId = mt.ManagedTypeId
WHERE mt.TypeName = 'System.Group'
	AND bme.IsDeleted = 0
ORDER BY bme.DisplayName`

// GroupOptions returns every group, cached for metadataCacheTTL.
func (db *DB) GroupOptions(ctx context.Context) ([]Option, error) {
	return db.cache().options.get(ctx, "groups", metadataCacheTTL, func(ctx context.Context) ([]Option, error) {
		return runOptionsQuery(ctx, db.Operational, groupListQuery, nil)
	})
}

// SearchGroups backs the /groups resource endpoint used by the query
// editor's group picker.
func SearchGroups(ctx context.Context, db *DB, search string) ([]Option, error) {
	groups, err := db.GroupOptions(ctx)
	if err != nil {
		return nil, err
	}
	return searchOptions(groups, search, defaultSearchLimit), nil
}
