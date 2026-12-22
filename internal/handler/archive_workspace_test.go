package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestArchiveWorkspacePermissionsAndMirrorRevocation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE TABLE tenants(id INTEGER PRIMARY KEY, archive_enabled BOOLEAN, deleted_at DATETIME)").Error)
	require.NoError(t, db.Exec("INSERT INTO tenants VALUES(1,true,NULL)").Error)
	require.NoError(t, db.AutoMigrate(&types.ArchiveFolder{}, &types.ArchiveTemplate{}, &types.ArchiveSettings{}))
	folder := types.ArchiveFolder{ID: "folder", TenantID: 1, Name: "Project", Members: `{"viewer":"view","editor":"edit"}`}
	require.NoError(t, db.Create(&folder).Error)
	h := NewSmartArchiveHandler(nil, db)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		user := c.GetHeader("actor")
		c.Set(types.UserIDContextKey.String(), user)
		c.Set(types.TenantIDContextKey.String(), uint64(1))
		c.Request = c.Request.WithContext(types.WithCaller(c.Request.Context(), types.Caller{UserID: user, TenantID: 1}))
		c.Next()
	})
	r.Use(h.MirrorAccess)
	r.GET("/kb", func(c *gin.Context) {
		kb := &types.KnowledgeBase{ID: "folder", TenantID: 1, Description: types.ManagedSmartArchiveKnowledgeBaseMarker + " folder/folder"}
		if !access.CanReadPrivateKB(c.Request.Context(), kb) {
			c.AbortWithStatus(403)
			return
		}
		c.Status(200)
	})
	r.GET("/workspace", h.Authorize, h.Workspace)
	r.PUT("/folders/:id", h.Authorize, h.Folder)
	r.POST("/templates", h.Authorize, h.Template)
	r.PUT("/access", h.Access)
	call := func(user, method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("actor", user)
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	require.Equal(t, 200, call("viewer", "GET", "/kb", "").Code)
	require.Equal(t, 403, call("other", "GET", "/kb", "").Code)
	require.Equal(t, 403, call("viewer", "POST", "/templates?folder_id=folder", "{}").Code)
	body := `{"name":"Invoice","definition":"{\"fields\":[{\"name\":\"Total\"}]}"}`
	for _, v := range []string{"1", "2"} {
		w := call("editor", "POST", "/templates?folder_id=folder", body)
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), `"version":`+v)
	}
	require.NoError(t, db.Model(&types.ArchiveFolder{}).Where("id = ?", "folder").Update("members", `{"editor":"edit"}`).Error)
	require.Equal(t, 200, call("editor", "PUT", "/folders/folder", `{"name":"Project Renamed","parent_id":"inaccessible-parent","members":"{\"editor\":\"edit\"}"}`).Code)
	require.Equal(t, 403, call("viewer", "GET", "/kb", "").Code)
	require.Equal(t, 403, call("viewer", "GET", "/workspace?folder_id=folder", "").Code)
	require.Equal(t, 200, call("editor", "PUT", "/access", `{"enabled":false}`).Code)
	require.Equal(t, 403, call("editor", "GET", "/workspace", "").Code)
	require.Equal(t, 403, call("editor", "GET", "/kb", "").Code)
}
