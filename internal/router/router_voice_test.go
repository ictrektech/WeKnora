package router

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type voiceKB struct{ reparseRouteKB }

func (*voiceKB) ListKnowledgeBases(context.Context) ([]*types.KnowledgeBase, error) {
	return []*types.KnowledgeBase{
		{ID: "kb", Name: "Meetings", TenantID: 7, CreatorID: "user"},
		{ID: "faq", Type: "faq", TenantID: 7, CreatorID: "user"},
		{ID: "other", Name: "Other", TenantID: 7, CreatorID: "other"},
	}, nil
}

type voiceDocuments struct {
	reparseRouteKnowledge
	calls int
}

func (s *voiceDocuments) VoiceTranscript(_ context.Context, kb, id string, f *multipart.FileHeader, captions, expected string, retry bool) (*types.Knowledge, string, error) {
	s.calls++
	if f == nil {
		return nil, "missing", nil
	}
	return &types.Knowledge{ID: "doc", ParseStatus: types.ParseStatusFinalizing, EnableStatus: "enabled"}, "created", nil
}

func TestVoiceRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enabled := true
	cfg := &config.Config{Tenant: &config.TenantConfig{EnableRBAC: &enabled}}
	kg, kb, queue := &voiceDocuments{}, &voiceKB{}, &reparseRouteQueue{}
	h := handler.NewKnowledgeHandler(cfg, kg, kb, nil, nil, nil, nil, nil, queue, nil, nil)
	bases := handler.NewKnowledgeBaseHandler(cfg, kb, kg, nil, nil, queue, nil, nil, nil, nil, nil)
	guards := newRBACGuards(cfg, bases, nil, h, nil, nil, kb, kg, nil, nil, nil)
	r := gin.New()
	role := types.TenantRoleContributor
	r.Use(middleware.ErrorHandler(), func(c *gin.Context) {
		ctx := types.WithCaller(c.Request.Context(), types.Caller{TenantID: 7, UserID: "user", Role: role})
		c.Request = c.Request.WithContext(types.WithExecutionTenant(ctx, 7))
		c.Set(types.TenantIDContextKey.String(), uint64(7))
		c.Next()
	})
	v1 := r.Group("/api/v1", guards.apiKeyAuthorizer.Middleware())
	RegisterKnowledgeRoutes(v1, h, guards)
	RegisterKnowledgeBaseRoutes(v1, bases, guards)
	const base = "/api/v1/knowledge-bases"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", base+"?voice_targets=1", nil))
	require.JSONEq(t, `{"voice_targets":[{"id":"kb","name":"Meetings"}]}`, w.Body.String())
	const path = base + "/kb/knowledge/voice"
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", path+"/r", nil))
	require.JSONEq(t, `{"action":"missing"}`, w.Body.String())
	upload := func() *httptest.ResponseRecorder {
		var b bytes.Buffer
		form := multipart.NewWriter(&b)
		require.NoError(t, form.WriteField("record", "r"))
		require.NoError(t, form.WriteField("captions", `[{"text":"x","start":1,"end":2}]`))
		f, e := form.CreateFormFile("file", "meeting.wav")
		require.NoError(t, e)
		_, e = f.Write([]byte("RIFF"))
		require.NoError(t, e)
		require.NoError(t, form.Close())
		req := httptest.NewRequest(http.MethodPost, path, &b)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	w = upload()
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"ready":true`)
	role = types.TenantRoleViewer
	require.Equal(t, 403, upload().Code)
	require.Equal(t, 2, kg.calls)
}
