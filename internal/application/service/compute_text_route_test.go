package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/infrastructure/docparser"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

type stubComputeTextCatalog struct {
	models map[string]docparser.ComputeTextModelInfo
}

func (s stubComputeTextCatalog) LookupTextModel(origin, modelID string) (docparser.ComputeTextModelInfo, bool) {
	model, ok := s.models[origin+"|"+modelID]
	return model, ok
}

func TestValidateComputeTextRouteModes(t *testing.T) {
	ctx := context.Background()
	if got, err := ValidateComputeTextRoute(ctx, nil, nil, nil, nil); err != nil || got != nil {
		t.Fatalf("nil route = %+v, %v; want nil, nil", got, err)
	}
	if got, err := ValidateComputeTextRoute(ctx, nil, nil, &types.ComputeTextRouteConfig{
		Mode: types.ComputeTextRouteInherit,
	}, nil); err != nil || got == nil || got.Mode != types.ComputeTextRouteInherit || got.HasTargets() {
		t.Fatalf("inherit route = %+v, %v", got, err)
	}
	if got, err := ValidateComputeTextRoute(ctx, nil, nil, &types.ComputeTextRouteConfig{
		Mode:    types.ComputeTextRouteInherit,
		Targets: []types.ComputeTextTarget{{NodeOrigin: "https://stale.test", ModelID: "stale"}},
	}, nil); err != nil || got == nil || got.Mode != types.ComputeTextRouteInherit || got.HasTargets() {
		t.Fatalf("inherit route with stale targets = %+v, %v", got, err)
	}
	if got, err := ValidateComputeTextRoute(ctx, nil, nil, &types.ComputeTextRouteConfig{
		Mode: types.ComputeTextRouteLocal,
	}, nil); err != nil || got == nil || got.Mode != types.ComputeTextRouteLocal || got.HasTargets() {
		t.Fatalf("local route = %+v, %v", got, err)
	}
	if _, err := ValidateComputeTextRoute(ctx, nil, nil, &types.ComputeTextRouteConfig{
		Mode: types.ComputeTextRouteCustom,
	}, nil); err == nil {
		t.Fatal("custom route without targets must be rejected")
	}
	if _, err := ValidateComputeTextRoute(ctx, nil, nil, &types.ComputeTextRouteConfig{
		Mode: "invalid",
	}, nil); err == nil {
		t.Fatal("unknown route mode must be rejected")
	}

	const origin = "https://192.0.2.40:443"
	catalog := stubComputeTextCatalog{models: map[string]docparser.ComputeTextModelInfo{
		origin + "|chat-a": {ID: "chat-a", Name: "qwen3.5:9b", DisplayName: "Qwen 3.5 9B"},
	}}
	got, err := ValidateComputeTextRoute(ctx, catalog, nil, &types.ComputeTextRouteConfig{
		Mode:    types.ComputeTextRouteCustom,
		Targets: []types.ComputeTextTarget{{NodeOrigin: origin, ModelID: "chat-a"}},
	}, nil)
	if err != nil || got == nil || got.Mode != types.ComputeTextRouteCustom ||
		len(got.Targets) != 1 || got.Targets[0].ModelName != "Qwen 3.5 9B" {
		t.Fatalf("custom route = %+v, %v", got, err)
	}
}

type stubComputeTextDefaultsReader struct {
	interfaces.DocumentReader
	defaults *types.ComputeTextDefaults
}

func (s *stubComputeTextDefaultsReader) TextDefault(purpose string) *types.ComputeTextRouteConfig {
	return s.defaults.Route(purpose)
}

func TestEffectiveComputeTextRoutes(t *testing.T) {
	const (
		summaryOrigin  = "https://192.0.2.41:443"
		questionOrigin = "https://192.0.2.42:443"
	)
	defaults := &types.ComputeTextDefaults{
		Summary: &types.ComputeTextRouteConfig{
			Mode:    types.ComputeTextRouteCustom,
			Targets: []types.ComputeTextTarget{{NodeOrigin: summaryOrigin, ModelID: "summary-model"}},
		},
		Question: &types.ComputeTextRouteConfig{
			Mode:    types.ComputeTextRouteCustom,
			Targets: []types.ComputeTextTarget{{NodeOrigin: questionOrigin, ModelID: "question-model"}},
		},
	}
	svc := &knowledgeService{documentReader: &stubComputeTextDefaultsReader{defaults: defaults}}

	kb := &types.KnowledgeBase{}
	if got := svc.effectiveSummaryComputeRoute(kb); got == nil || got.Targets[0].NodeOrigin != summaryOrigin {
		t.Fatalf("summary inherit = %+v", got)
	}
	kb.SummaryComputeConfig = &types.ComputeTextRouteConfig{Mode: types.ComputeTextRouteLocal}
	if got := svc.effectiveSummaryComputeRoute(kb); got != nil {
		t.Fatalf("summary local = %+v, want nil", got)
	}
	kb.SummaryComputeConfig = &types.ComputeTextRouteConfig{
		Mode:    types.ComputeTextRouteCustom,
		Targets: []types.ComputeTextTarget{{NodeOrigin: "https://192.0.2.43:443", ModelID: "custom"}},
	}
	if got := svc.effectiveSummaryComputeRoute(kb); got == nil || got.Targets[0].NodeOrigin != "https://192.0.2.43:443" {
		t.Fatalf("summary custom = %+v", got)
	}

	if got := svc.effectiveQuestionComputeRoute(nil); got == nil || got.Targets[0].NodeOrigin != questionOrigin {
		t.Fatalf("question inherit = %+v", got)
	}
	if got := svc.effectiveQuestionComputeRoute(&types.ComputeTextRouteConfig{Mode: types.ComputeTextRouteLocal}); got != nil {
		t.Fatalf("question local = %+v, want nil", got)
	}
}
