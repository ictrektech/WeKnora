package service

import (
	"context"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestModelDownloadCancelAfterSuccessfulDelete(t *testing.T) {
	ctx := types.WithExecutionTenant(context.Background(), 1)
	m := &types.Model{ID: "pull", TenantID: 1, Source: types.ModelSourceLocal, Status: types.ModelStatusDownloading}
	kbs := &stubKBRepoForModelDelete{usages: []types.ModelUsageResource{{ID: "used"}}}
	svc := &modelService{repo: &stubModelRepoForDelete{model: m}, kbRepo: kbs, agentRepo: &stubAgentRepoForModelDelete{}}
	started, stopped := make(chan struct{}), make(chan struct{})
	svc.startDownload(ctx, m, func(ctx context.Context, _ string) error {
		close(started)
		<-ctx.Done()
		close(stopped)
		return ctx.Err()
	})
	defer svc.CancelModelDownload(ctx, m.ID)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("pull not started")
	}
	require.Error(t, svc.DeleteModel(ctx, m.ID))
	_, running := svc.downloads.Load(modelDownloadKey{1, m.ID})
	require.True(t, running)
	kbs.usages = nil
	require.NoError(t, svc.DeleteModel(ctx, m.ID))
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("pull not canceled")
	}
	require.Equal(t, types.ModelStatusDownloading, m.Status)
}

func TestModelCreateAPISourcesDoNotPull(t *testing.T) {
	for _, src := range []types.ModelSource{types.ModelSourceRemote, types.ModelSourceOpenAI, types.ModelSourceAliyun} {
		repo := &stubCopyModelRepo{}
		svc := &modelService{repo: repo}
		m := &types.Model{Source: src, Status: types.ModelStatusDownloading}
		require.NoError(t, svc.CreateModel(context.Background(), m))
		require.Equal(t, types.ModelStatusActive, repo.created.Status)
	}
}

func TestModelDownloadStateDoesNotFollowRemoteUpdate(t *testing.T) {
	ctx := types.WithExecutionTenant(context.Background(), 1)
	for _, tc := range []struct{ before, after types.ModelStatus }{
		{types.ModelStatusDownloading, types.ModelStatusActive},
		{types.ModelStatusDownloadFailed, types.ModelStatusActive},
		{types.ModelStatusUnavailable, types.ModelStatusUnavailable},
	} {
		model := &types.Model{ID: "api", TenantID: 1, Source: types.ModelSourceRemote, Status: tc.before}
		repo := &stubModelRepoForDelete{model: model, update: func(row *types.Model) error {
			require.Equal(t, tc.after, row.Status)
			return nil
		}}
		svc := &modelService{repo: repo}
		require.NoError(t, svc.UpdateModel(ctx, model))
		require.Equal(t, tc.after, model.Status)
	}
}
