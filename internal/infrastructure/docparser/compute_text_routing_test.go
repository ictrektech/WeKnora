package docparser

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestComputeRoutingTextDefaultsPersistAndClear(t *testing.T) {
	const (
		origin  = "https://192.0.2.30:443"
		modelID = "chat-a"
		token   = "private-node-token"
	)
	router, err := NewComputeRouter(nil, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := ComputeRoutingConfig{
		Enabled:  true,
		Strategy: "order",
		Nodes: []ComputeNode{{
			Origin: origin,
			Weight: 1,
			Token:  token,
			TextModels: []ComputeTextModelInfo{{
				ID:          modelID,
				Name:        "qwen3.5:9b",
				DisplayName: "Qwen 3.5 9B",
			}},
		}},
		TextDefaults: &types.ComputeTextDefaults{
			Summary: &types.ComputeTextRouteConfig{
				Targets: []types.ComputeTextTarget{{NodeOrigin: origin, ModelID: modelID}},
			},
			Question: &types.ComputeTextRouteConfig{
				Targets:         []types.ComputeTextTarget{{NodeOrigin: origin, ModelID: modelID}},
				FallbackToLocal: true,
			},
		},
	}
	if err := router.Save(cfg); err != nil {
		t.Fatal(err)
	}
	summary := router.TextDefault(types.ComputeTextPurposeSummary)
	if summary == nil || summary.Mode != types.ComputeTextRouteCustom ||
		len(summary.Targets) != 1 || summary.Targets[0].ModelName != "Qwen 3.5 9B" {
		t.Fatalf("unexpected summary default: %+v", summary)
	}
	question := router.TextDefault(types.ComputeTextPurposeQuestion)
	if question == nil || !question.FallbackToLocal {
		t.Fatalf("unexpected question default: %+v", question)
	}

	// An old client omitting text_defaults must not wipe the deployment defaults.
	cfg = router.Config()
	cfg.TextDefaults = nil
	if err := router.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if router.TextDefault(types.ComputeTextPurposeSummary) == nil {
		t.Fatal("omitting text_defaults should preserve the existing defaults")
	}

	// An explicit empty object clears them.
	cfg = router.Config()
	cfg.TextDefaults = &types.ComputeTextDefaults{}
	if err := router.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if router.TextDefault(types.ComputeTextPurposeSummary) != nil ||
		router.TextDefault(types.ComputeTextPurposeQuestion) != nil {
		t.Fatal("explicit empty text_defaults should clear the defaults")
	}
}

func TestComputeRoutingRejectsUnknownDefaultModel(t *testing.T) {
	const (
		origin  = "https://192.0.2.31:443"
		modelID = "chat-a"
		token   = "private-node-token"
	)
	router, err := NewComputeRouter(nil, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := ComputeRoutingConfig{
		Enabled:  true,
		Strategy: "order",
		Nodes: []ComputeNode{{
			Origin: origin,
			Weight: 1,
			Token:  token,
			TextModels: []ComputeTextModelInfo{{
				ID:   modelID,
				Name: "authorized",
			}},
		}},
		TextDefaults: &types.ComputeTextDefaults{
			Summary: &types.ComputeTextRouteConfig{
				Targets: []types.ComputeTextTarget{{NodeOrigin: origin, ModelID: "missing"}},
			},
		},
	}
	err = router.Save(cfg)
	if !errors.Is(err, ErrInvalidComputeRouting) {
		t.Fatalf("expected ErrInvalidComputeRouting for an undiscovered model, got %v", err)
	}
}

func TestComputeRoutingDefaultRouteCannotUseLocalNode(t *testing.T) {
	router, err := NewComputeRouter(nil, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	err = router.Save(ComputeRoutingConfig{
		Enabled:  true,
		Strategy: "order",
		Nodes: []ComputeNode{{
			Origin: "https://192.0.2.32:443",
			Weight: 1,
			Token:  "private-node-token",
		}},
		TextDefaults: &types.ComputeTextDefaults{
			Summary: &types.ComputeTextRouteConfig{
				Targets: []types.ComputeTextTarget{{NodeOrigin: ComputeNodeLocal, ModelID: "local"}},
			},
		},
	})
	if !errors.Is(err, ErrInvalidComputeRouting) {
		t.Fatalf("expected ErrInvalidComputeRouting for a local default target, got %v", err)
	}
}
