package handler

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/testutil"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestModelLifecycleDelete(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Model{}))
	require.NoError(t, db.Exec(testutil.KnowledgeBasesDDL).Error)
	require.NoError(t, db.Exec("CREATE TABLE custom_agents (id TEXT, tenant_id INTEGER, config TEXT, deleted_at DATETIME)").Error)
	require.NoError(t, db.Exec("INSERT INTO knowledge_bases (id,name,tenant_id,summary_model_id,embedding_model_id) VALUES ('kb','Test',1,'used','embed')").Error)
	repo := repository.NewModelRepository(db)
	svc := service.NewModelService(nil, repo, repository.NewKnowledgeBaseRepository(db), repository.NewCustomAgentRepository(db), nil, nil, nil, nil)
	h := NewModelHandler(svc, nil)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	r.GET("/models/:id", h.GetModel)
	r.DELETE("/models/:id", h.DeleteModel)
	ctx := types.WithExecutionTenant(context.Background(), 1)
	ctx = context.WithValue(ctx, types.UserIDContextKey, "self")
	ctx = context.WithValue(ctx, types.TenantRoleContextKey, types.TenantRoleAdmin)
	request := func(ctx context.Context, method, id string, want int) string {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/models/"+id, nil).WithContext(ctx))
		require.Equal(t, want, w.Code, w.Body.String())
		return w.Body.String()
	}
	for _, tc := range []struct {
		id     string
		source types.ModelSource
		status types.ModelStatus
		want   int
	}{
		{"local", types.ModelSourceLocal, types.ModelStatusDownloading, 200},
		{"failed", types.ModelSourceLocal, types.ModelStatusDownloadFailed, 200},
		{"remote", types.ModelSourceRemote, types.ModelStatusDownloading, 200},
		{"unavailable", types.ModelSourceRemote, types.ModelStatusUnavailable, 200},
		{"used", types.ModelSourceRemote, types.ModelStatusDownloading, 400},
		{"builtin", types.ModelSourceRemote, types.ModelStatusUnavailable, 403},
		{"other", types.ModelSourceRemote, types.ModelStatusDownloading, 404},
	} {
		m := &types.Model{ID: tc.id, TenantID: 1, Source: tc.source, Status: tc.status, IsBuiltin: tc.id == "builtin"}
		if tc.id == "other" {
			m.OwnerUserID = "someone-else"
		}
		if tc.id == "remote" {
			m.OwnerUserID = "self"
		}
		require.NoError(t, db.Create(m).Error)
		_, err := svc.GetModelByID(ctx, tc.id)
		require.Error(t, err)
		if tc.id != "other" {
			require.Contains(t, request(ctx, "GET", tc.id, 200), string(tc.status))
		}
		viewer := context.WithValue(ctx, types.TenantRoleContextKey, types.TenantRoleViewer)
		if tc.id == "local" {
			request(viewer, "DELETE", tc.id, 403)
		}
		caller := ctx
		if tc.id == "remote" {
			caller = viewer
		}
		body := request(caller, "DELETE", tc.id, tc.want)
		if tc.id == "used" {
			require.Contains(t, body, `"code":2300`)
		}
		if tc.want == 200 {
			request(ctx, "GET", tc.id, 404)
		}
	}
}
