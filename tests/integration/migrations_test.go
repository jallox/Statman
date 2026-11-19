//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

func TestMigrationsUpDownUp(t *testing.T) {
	database := qa.NewTestDB(t)
	ctx := context.Background()

	requireTable(t, database, "users", true)
	requireTable(t, database, "monitors", true)
	requireTable(t, database, "status_pages", true)

	roles, err := database.Repos.Roles.List(ctx)
	require.NoError(t, err)
	assert.Len(t, roles, 4, "seed migration should create the four built-in roles")

	database.MigrateDownAll(t)
	requireTable(t, database, "users", false)
	requireTable(t, database, "monitors", false)
	requireTable(t, database, "status_pages", false)

	database.MustMigrate(t)
	requireTable(t, database, "users", true)
	roles, err = database.Repos.Roles.List(ctx)
	require.NoError(t, err)
	assert.Len(t, roles, 4)
}

func requireTable(t *testing.T, database *qa.TestDB, table string, exists bool) {
	t.Helper()
	var found bool
	err := database.Pool.QueryRow(context.Background(),
		"SELECT to_regclass('public."+table+"') IS NOT NULL").Scan(&found)
	require.NoError(t, err)
	assert.Equal(t, exists, found, "table %s existence", table)
}
