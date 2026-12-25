package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/testutil"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestModelUsageHTTP(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Model{}))
	for _, ddl := range []string{
		testutil.KnowledgeBasesDDL,
		"CREATE TABLE custom_agents (id TEXT, name TEXT, tenant_id INTEGER, config TEXT, deleted_at DATETIME)",
		"CREATE TABLE tenants (id INTEGER PRIMARY KEY, memory_config TEXT, deleted_at DATETIME)",
		"INSERT INTO tenants VALUES (1,NULL,NULL)",
		"INSERT INTO knowledge_bases (id,name,tenant_id,summary_model_id,embedding_model_id,private_owner_id) VALUES ('k','Public',1,'a','e',''), ('hidden','Private',1,'a','e','other')",
	} {
		require.NoError(t, db.Exec(ddl).Error)
	}
	for _, id := range []string{"a", "b"} {
		require.NoError(t, db.Create(&types.Model{ID: id, TenantID: 1, Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive}).Error)
	}
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	h := NewModelHandlerWithUsage(nil, nil, repository.NewModelUsageStore(db))
	router.GET("/models/:id/usages", h.ModelUsages)
	router.POST("/models/:id/replace", h.ReplaceModelUsages)
	request := func(role types.TenantRole, body string, status int) string {
		method, path := "GET", "/models/a/usages"
		if body != "" {
			method, path = "POST", "/models/a/replace"
		}
		ctx := types.WithExecutionTenant(context.Background(), 1)
		ctx = context.WithValue(ctx, types.TenantRoleContextKey, role)
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, w.Body.String())
		return w.Body.String()
	}
	const admin = types.TenantRoleAdmin
	request(types.TenantRoleViewer, "", 403)
	data := request(admin, "", 200)
	require.Contains(t, data, `"knowledge_base_total":2`)
	require.NotContains(t, data, "Private")
	require.NotContains(t, data, "hidden")
	const body = `{"target_id":"b","delete_source":true,"selected":{"knowledge_bases":[{"id":"k","bindings":["summary_model"]}]}}`
	request(types.TenantRoleViewer, body, 403)
	request(admin, "{}", 400)
	request(admin, body, 409)
	request(admin, strings.Replace(body, "true", "false", 1), 200)
	request(admin, body, 409)
	require.Contains(t, request(admin, "", 200), `"knowledge_base_total":1`)
}
