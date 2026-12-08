package schedulergateway

import (
	"context"
	"errors"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openTestModelsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE models (
			id varchar(64) PRIMARY KEY,
			tenant_id integer NOT NULL,
			owner_user_id varchar(36) DEFAULT '',
			name text NOT NULL,
			display_name varchar(255) DEFAULT '',
			type text NOT NULL,
			source text NOT NULL,
			description text DEFAULT '',
			parameters text DEFAULT '{}',
			is_default boolean DEFAULT false,
			is_builtin boolean DEFAULT false,
			managed_by varchar(32) DEFAULT '',
			status text DEFAULT 'active',
			created_at datetime,
			updated_at datetime,
			deleted_at datetime
		)
	`).Error)
	return db
}

func TestReconcileBuiltinModels_MissingEmbeddingMarksUnavailableWithoutDeleting(t *testing.T) {
	db := openTestModelsDB(t)
	seed := []types.Model{
		{
			ID: "hybrag-ollama-qwen35-2b-qa", TenantID: 10000,
			Name: "v-scheduler/ollama-qa/qwen3.5:2b", Type: types.ModelTypeKnowledgeQA,
			Source: types.ModelSourceRemote, IsBuiltin: true, ManagedBy: types.BuiltinModelManagedBy,
			Status: types.ModelStatusUnavailable,
			Parameters: types.ModelParameters{BaseURL: Gateway},
		},
		{
			ID: "hybrag-ollama-bge-m3-embedding", TenantID: 10000,
			Name: "v-scheduler/ollama-embedding/bge-m3:latest", Type: types.ModelTypeEmbedding,
			Source: types.ModelSourceRemote, IsBuiltin: true, ManagedBy: types.BuiltinModelManagedBy,
			IsDefault: true, Status: types.ModelStatusActive,
			Parameters: types.ModelParameters{BaseURL: Gateway},
		},
		{
			ID: "user-custom-embed", TenantID: 10000,
			Name: "text-embedding-3-small", Type: types.ModelTypeEmbedding,
			Source: types.ModelSourceRemote, IsBuiltin: false, ManagedBy: "",
			IsDefault: false, Status: types.ModelStatusActive,
			Parameters: types.ModelParameters{BaseURL: "https://api.openai.com/v1"},
		},
	}
	for i := range seed {
		require.NoError(t, db.Create(&seed[i]).Error)
	}

	// Only QA is published; bge-m3 is missing.
	res, err := ReconcileBuiltinModels(context.Background(), db, func(context.Context) (map[string]struct{}, error) {
		return map[string]struct{}{
			"v-scheduler/ollama-qa/qwen3.5:2b": {},
		}, nil
	})
	require.NoError(t, err)
	require.Equal(t, 2, res.Checked)
	require.Equal(t, []string{"hybrag-ollama-qwen35-2b-qa"}, res.Activated)
	require.Equal(t, []string{"hybrag-ollama-bge-m3-embedding"}, res.Unavailable)

	var qa, emb, custom types.Model
	require.NoError(t, db.Where("id = ?", "hybrag-ollama-qwen35-2b-qa").First(&qa).Error)
	require.Equal(t, types.ModelStatusActive, qa.Status)

	// Historical KB reference row is preserved (not deleted), but marked unavailable & not default.
	require.NoError(t, db.Where("id = ?", "hybrag-ollama-bge-m3-embedding").First(&emb).Error)
	require.Equal(t, types.ModelStatusUnavailable, emb.Status)
	require.False(t, emb.IsDefault)
	require.False(t, emb.DeletedAt.Valid)

	// User model untouched.
	require.NoError(t, db.Where("id = ?", "user-custom-embed").First(&custom).Error)
	require.Equal(t, types.ModelStatusActive, custom.Status)

	// Now bge-m3 becomes published -> automatically activated.
	res2, err := ReconcileBuiltinModels(context.Background(), db, func(context.Context) (map[string]struct{}, error) {
		return map[string]struct{}{
			"v-scheduler/ollama-qa/qwen3.5:2b":           {},
			"v-scheduler/ollama-embedding/bge-m3:latest": {},
		}, nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"hybrag-ollama-bge-m3-embedding"}, res2.Activated)
	require.Empty(t, res2.Unavailable)

	require.NoError(t, db.Where("id = ?", "hybrag-ollama-bge-m3-embedding").First(&emb).Error)
	require.Equal(t, types.ModelStatusActive, emb.Status)
}

func TestReconcileBuiltinModels_FetchErrorLeavesRowsUntouched(t *testing.T) {
	db := openTestModelsDB(t)
	row := types.Model{
		ID: "hybrag-ollama-bge-m3-embedding", TenantID: 10000,
		Name: "v-scheduler/ollama-embedding/bge-m3:latest", Type: types.ModelTypeEmbedding,
		Source: types.ModelSourceRemote, IsBuiltin: true, ManagedBy: types.BuiltinModelManagedBy,
		Status: types.ModelStatusUnavailable, Parameters: types.ModelParameters{BaseURL: Gateway},
	}
	require.NoError(t, db.Create(&row).Error)

	_, err := ReconcileBuiltinModels(context.Background(), db, func(context.Context) (map[string]struct{}, error) {
		return nil, errors.New("Scheduler gateway binding required")
	})
	require.Error(t, err)

	var after types.Model
	require.NoError(t, db.Where("id = ?", row.ID).First(&after).Error)
	require.Equal(t, types.ModelStatusUnavailable, after.Status)
}
