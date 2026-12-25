package repository

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestModelReplacement(t *testing.T) {
	db := setupModelUsageTestDB(t)
	ctx := types.WithExecutionTenant(context.Background(), 1)
	store := NewModelUsageStore(db)
	require.NoError(t, db.AutoMigrate(&types.Model{}))
	require.NoError(t, db.Exec(`CREATE TABLE tenants (id INTEGER PRIMARY KEY, memory_config TEXT, updated_at DATETIME, deleted_at DATETIME)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO tenants VALUES (1,'{"extract_model_id":"old","other":1}',NULL,NULL)`).Error)
	for _, id := range []string{"old", "new", "wrong", "foreign", "inactive"} {
		m := &types.Model{ID: id, TenantID: 1, Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive}
		switch id {
		case "wrong":
			m.Type = types.ModelTypeEmbedding
		case "foreign":
			m.TenantID = 2
		case "inactive":
			m.Status = "downloading"
		}
		require.NoError(t, db.Create(m).Error)
	}
	for i := 0; i < 53; i++ {
		k := makeKB(nil)
		k.SummaryModelID = "old"
		if i == 52 {
			k.TenantID = 2
		}
		require.NoError(t, db.Create(k).Error)
	}
	require.NoError(t, db.Exec(`INSERT INTO custom_agents (id,name,tenant_id,config) VALUES ('a','agent',1,'{"model_id":"old","question_suggestions":{"follow_ups":{"model_id":"old"}},"unknown":"old"}')`).Error)
	d, err := store.List(ctx, "old")
	require.NoError(t, err)
	require.Len(t, d.KnowledgeBases, 52)
	require.Len(t, d.Agents, 1)
	require.Len(t, d.Agents[0].Bindings, 2)
	require.Len(t, d.LongTermMemory.Bindings, 1)
	req := ModelReplacement{TargetID: "new", Selected: d, DeleteSource: true}
	for _, id := range []string{"old", "wrong", "foreign", "inactive"} {
		bad := req
		bad.TargetID = id
		require.Error(t, store.Replace(ctx, "old", bad))
	}
	req.Selected.KnowledgeBases = d.KnowledgeBases[:1]
	require.Error(t, store.Replace(ctx, "old", req))
	after, err := store.List(ctx, "old")
	require.NoError(t, err)
	require.Equal(t, d, after)
	req.DeleteSource = false
	require.NoError(t, store.Replace(ctx, "old", req))
	require.Error(t, store.Replace(ctx, "old", req))
	var config string
	require.NoError(t, db.Raw("SELECT config FROM custom_agents WHERE id='a'").Scan(&config).Error)
	require.JSONEq(t, `{"model_id":"new","question_suggestions":{"follow_ups":{"model_id":"new"}},"unknown":"old"}`, config)
	req.Selected, err = store.List(ctx, "old")
	require.NoError(t, err)
	require.Len(t, req.Selected.KnowledgeBases, 51)
	req.DeleteSource = true
	require.NoError(t, store.Replace(ctx, "old", req))
	m, err := NewModelRepository(db).GetByID(ctx, 1, "old")
	require.NoError(t, err)
	require.Nil(t, m)
	count, err := NewKnowledgeBaseRepository(db).CountByModelID(ctx, 2, "old")
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
}

func TestModelDownloadCompletionIsConditional(t *testing.T) {
	db := setupModelUsageTestDB(t)
	require.NoError(t, db.AutoMigrate(&types.Model{}))
	repo := NewModelRepository(db)
	ctx := types.WithExecutionTenant(context.Background(), 1)
	for _, id := range []string{"local", "remote", "deleted", "edited"} {
		m := &types.Model{ID: id, TenantID: 1, Name: "model", Source: types.ModelSourceLocal, Status: types.ModelStatusDownloading}
		require.NoError(t, db.Create(m).Error)
		switch id {
		case "deleted":
			require.NoError(t, repo.Delete(ctx, 1, id))
		case "remote":
			require.NoError(t, db.Model(m).Updates(map[string]any{"source": "remote", "status": "active"}).Error)
		case "edited":
			require.NoError(t, db.Model(m).Update("display_name", "changed").Error)
		}
		require.NoError(t, repo.FinishDownload(ctx, 1, id, "model", types.ModelStatusDownloadFailed))
		got, err := repo.GetByID(ctx, 1, id)
		require.NoError(t, err)
		switch id {
		case "deleted":
			require.Nil(t, got)
		case "remote":
			require.Equal(t, types.ModelStatusActive, got.Status)
		default:
			require.Equal(t, types.ModelStatusDownloadFailed, got.Status)
		}
		if id == "edited" {
			require.Equal(t, "changed", got.DisplayName)
		}
	}
}
