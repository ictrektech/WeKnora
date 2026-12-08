package runtime_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/models/api"
	"github.com/Tencent/WeKnora/internal/models/api/openaicompletions"
	modelruntime "github.com/Tencent/WeKnora/internal/models/runtime"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Check the shipped endpoint and generated request together: a valid thinking
// dialect alone does not prove that the selected backend accepts it.
func TestVOSOllamaDefaultsUseNativeThinkingControl(t *testing.T) {
	script, err := os.ReadFile("../../../scripts/docker-entrypoint.sh")
	require.NoError(t, err)
	_, body, found := strings.Cut(string(script), "\nbuiltin_models:\n")
	require.True(t, found)
	body, _, found = strings.Cut(body, "\nEOF\n")
	require.True(t, found)
	var config struct {
		Models []types.BuiltinModelEntry `yaml:"builtin_models"`
	}
	require.NoError(t, yaml.Unmarshal([]byte("builtin_models:\n"+body), &config))
	checked := 0
	for _, model := range config.Models {
		if model.Type != types.ModelTypeKnowledgeQA && model.Type != types.ModelTypeVLLM {
			continue
		}
		checked++
		t.Run(model.ID, func(t *testing.T) {
			require.Equal(t, "http://model-hub-ollama-qa:11434/v1", model.Parameters.BaseURL)
			resolved, err := modelruntime.Resolve(modelruntime.Ref{
				Provider: model.Parameters.Provider, Model: model.Name, BaseURL: model.Parameters.BaseURL,
				ModelType: model.Type, Extra: model.Parameters.ExtraConfig,
			})
			require.NoError(t, err)
			client := openaicompletions.New(openaicompletions.Config{
				Endpoint: api.Endpoint{Model: model.Name}, Settings: resolved.OpenAICompletions,
				ThinkingLevels: resolved.ThinkingLevels,
			})
			for _, stream := range []bool{false, true} {
				off := false
				request, err := client.BuildRequestBody([]api.Message{{Role: "user", Content: "Generate questions"}}, &api.Options{Thinking: &off}, stream)
				require.NoError(t, err)
				require.Equal(t, "none", request["reasoning_effort"])
				require.NotContains(t, request, "think")
				require.NotContains(t, request, "chat_template_kwargs")
			}
		})
	}
	require.Equal(t, 2, checked)
}

func runEntrypointBackendGenerator(t *testing.T, baseURL string, bindingToken string) []types.BuiltinModelEntry {
	t.Helper()
	script, err := os.ReadFile("../../../scripts/docker-entrypoint.sh")
	require.NoError(t, err)
	_, yamlBody, found := strings.Cut(string(script), "\nbuiltin_models:\n")
	require.True(t, found)
	yamlBody, rest, found := strings.Cut(yamlBody, "\nEOF\n")
	require.True(t, found)
	_, pyBody, found := strings.Cut(rest, "<<'PYBACKEND'\n")
	require.True(t, found)
	pyBody, _, found = strings.Cut(pyBody, "\nPYBACKEND\n")
	require.True(t, found)

	dir := t.TempDir()
	outPath := filepath.Join(dir, "builtin_models.yaml")
	require.NoError(t, os.WriteFile(outPath, []byte("builtin_models:\n"+yamlBody+"\n"), 0o600))

	bindingPath := filepath.Join(dir, "scheduler-gateway.local.json")
	if bindingToken != "" {
		payload, _ := json.Marshal(map[string]any{"token": bindingToken})
		require.NoError(t, os.WriteFile(bindingPath, payload, 0o600))
	}

	cmd := exec.Command("python3", "-c", pyBody, outPath)
	cmd.Env = append(os.Environ(),
		"HYBRAG_MODEL_BACKEND=scheduler",
		"HYBRAG_V_ROUTER_URL="+baseURL,
		"HYBRAG_V_ROUTER_API_KEY=",
		"HYBRAG_SCHEDULER_BINDING_FILE="+bindingPath,
	)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "python generator failed: %s", string(output))

	generated, err := os.ReadFile(outPath)
	require.NoError(t, err)
	var cfg struct {
		Models []types.BuiltinModelEntry `yaml:"builtin_models"`
	}
	require.NoError(t, yaml.Unmarshal(generated, &cfg))
	return cfg.Models
}

func TestEntrypointSchedulerModelsRequirePublishedCatalog(t *testing.T) {
	t.Run("missing bge-m3 marks embedding unavailable and non-default", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, "/v1/models", r.URL.Path)
			require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{
					{"id": "v-scheduler/ollama-qa/qwen3.5:2b"},
				},
			})
		}))
		defer srv.Close()

		models := runEntrypointBackendGenerator(t, srv.URL, "test-token")
		byID := map[string]types.BuiltinModelEntry{}
		for _, m := range models {
			byID[m.ID] = m
		}
		require.Equal(t, types.ModelStatusActive, byID["hybrag-ollama-qwen35-2b-qa"].Status)
		require.Equal(t, types.ModelStatusActive, byID["hybrag-ollama-qwen35-2b-vlm"].Status)
		require.Equal(t, types.ModelStatusUnavailable, byID["hybrag-ollama-bge-m3-embedding"].Status)
		require.False(t, byID["hybrag-ollama-bge-m3-embedding"].IsDefault)
		require.Equal(t, types.ModelStatusUnavailable, byID["hybrag-ollama-bge-reranker-v2-m3-rerank"].Status)
		require.False(t, byID["hybrag-ollama-bge-reranker-v2-m3-rerank"].IsDefault)
	})

	t.Run("published bge-m3 activates embedding row", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{
					{"id": "v-scheduler/ollama-qa/qwen3.5:2b"},
					{"id": "v-scheduler/ollama-embedding/bge-m3:latest"},
				},
			})
		}))
		defer srv.Close()

		models := runEntrypointBackendGenerator(t, srv.URL, "test-token")
		byID := map[string]types.BuiltinModelEntry{}
		for _, m := range models {
			byID[m.ID] = m
		}
		require.Equal(t, types.ModelStatusActive, byID["hybrag-ollama-bge-m3-embedding"].Status)
		require.Equal(t, types.ModelStatusUnavailable, byID["hybrag-ollama-bge-reranker-v2-m3-rerank"].Status)
	})

	t.Run("unbound startup never marks scheduler models active", func(t *testing.T) {
		models := runEntrypointBackendGenerator(t, "http://127.0.0.1:1", "")
		require.Len(t, models, 4)
		for _, m := range models {
			require.Equal(t, types.ModelStatusUnavailable, m.Status, "model %s should not be active without catalog verification", m.ID)
			require.False(t, m.IsDefault)
		}
	})
}
