package schedulergateway

import (
	"errors"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestTranslateError_UnknownModelPreservesRawDiagnostic(t *testing.T) {
	raw := `HTTP 404: {"error":{"code":"NOT_FOUND","message":"unknown model or upstream"}}`
	translated, ok := TranslateError(
		errors.New(raw),
		"v-scheduler/ollama-embedding/bge-m3:latest",
		types.ModelTypeEmbedding,
	)
	require.True(t, ok)
	require.Equal(t, ErrCodeModelNotInstalled, translated.Code)
	require.Equal(t, "bge-m3:latest", translated.ModelName)
	require.Contains(t, translated.MessageZh, "bge-m3:latest")
	require.Contains(t, translated.MessageZh, "V-Scheduler")
	require.NotContains(t, translated.MessageZh, "unknown model or upstream")
	require.Contains(t, translated.MessageEn, "bge-m3:latest")
	require.Contains(t, translated.MessageEn, "V-Scheduler")
	require.Equal(t, raw, translated.RawError)
}

func TestTranslateError_ModelUnavailableError(t *testing.T) {
	err := &ModelUnavailableError{
		ModelID:   "hybrag-ollama-bge-m3-embedding",
		ModelName: "v-scheduler/ollama-embedding/bge-m3:latest",
		ModelType: types.ModelTypeEmbedding,
	}
	translated, ok := TranslateError(err, "", "")
	require.True(t, ok)
	require.Equal(t, ErrCodeModelNotInstalled, translated.Code)
	require.Equal(t, "bge-m3:latest", translated.ModelName)
	require.Contains(t, translated.MessageZh, "向量模型")
	require.Contains(t, translated.MessageZh, "bge-m3:latest")
	require.NotEmpty(t, translated.RawError)
}

func TestTranslateError_CatalogInitializingAndUpstreamUnavailable(t *testing.T) {
	initErr := errors.New(`{"error":{"code":"MODEL_CATALOG_INITIALIZING","message":"Model catalog is initializing"}}`)
	tr, ok := TranslateError(initErr, "v-scheduler/ollama-qa/qwen3.5:2b", types.ModelTypeKnowledgeQA)
	require.True(t, ok)
	require.Equal(t, ErrCodeCatalogInitializing, tr.Code)
	require.Equal(t, "qwen3.5:2b", tr.ModelName)
	require.Equal(t, initErr.Error(), tr.RawError)

	downErr := errors.New(`{"error":{"code":"UPSTREAM_UNAVAILABLE","message":"upstream is not ready"}}`)
	tr2, ok := TranslateError(downErr, "v-scheduler/ollama-embedding/bge-m3:latest", types.ModelTypeEmbedding)
	require.True(t, ok)
	require.Equal(t, ErrCodeUpstreamUnavailable, tr2.Code)
	require.Equal(t, downErr.Error(), tr2.RawError)
}

func TestTranslateError_UnrelatedErrorNotMatched(t *testing.T) {
	_, ok := TranslateError(errors.New("context deadline exceeded"), "gpt-4o", types.ModelTypeKnowledgeQA)
	require.False(t, ok)
}
