package container

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestArchiveAccessSnapshot(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE TABLE tenants(id INTEGER PRIMARY KEY, legal_workspace_config TEXT, archive_enabled BOOLEAN, deleted_at DATETIME)").Error)
	require.NoError(t, db.Exec(`INSERT INTO tenants(id,legal_workspace_config) VALUES(1,'{"enabled":false}'),(2,'{"enabled":true}'),(3,NULL)`).Error)
	t.Setenv(types.LegalWorkspaceDefaultEnabledEnv, "true")
	require.NoError(t, initializeArchiveAccess(db))
	require.NoError(t, db.Exec("UPDATE tenants SET archive_enabled=false WHERE id=2").Error)
	t.Setenv(types.LegalWorkspaceDefaultEnabledEnv, "false")
	require.NoError(t, initializeArchiveAccess(db))
	var states []bool
	require.NoError(t, db.Table("tenants").Order("id").Pluck("archive_enabled", &states).Error)
	require.Equal(t, []bool{false, false, true}, states)
}
