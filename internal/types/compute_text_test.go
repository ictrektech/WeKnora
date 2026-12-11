package types

import "testing"

func TestComputeTextRouteModeDefaults(t *testing.T) {
	if got := (*ComputeTextRouteConfig)(nil).EffectiveMode(); got != ComputeTextRouteInherit {
		t.Fatalf("nil route mode = %s, want inherit", got)
	}
	if got := (&ComputeTextRouteConfig{}).EffectiveMode(); got != ComputeTextRouteInherit {
		t.Fatalf("empty route mode = %s, want inherit", got)
	}
	if got := (&ComputeTextRouteConfig{
		Targets: []ComputeTextTarget{{NodeOrigin: "https://example.test", ModelID: "m"}},
	}).EffectiveMode(); got != ComputeTextRouteCustom {
		t.Fatalf("route with targets mode = %s, want custom", got)
	}
}

func TestResolveComputeTextRoutePrecedence(t *testing.T) {
	defaults := &ComputeTextRouteConfig{
		Mode:    ComputeTextRouteCustom,
		Targets: []ComputeTextTarget{{NodeOrigin: "https://default.test", ModelID: "default-model"}},
	}
	custom := &ComputeTextRouteConfig{
		Mode:    ComputeTextRouteCustom,
		Targets: []ComputeTextTarget{{NodeOrigin: "https://custom.test", ModelID: "custom-model"}},
	}

	if got := ResolveComputeTextRoute(nil, defaults); got == nil ||
		got.Targets[0].NodeOrigin != "https://default.test" {
		t.Fatalf("nil override did not inherit defaults: %+v", got)
	}
	if got := ResolveComputeTextRoute(&ComputeTextRouteConfig{Mode: ComputeTextRouteInherit}, defaults); got == nil ||
		got.Targets[0].NodeOrigin != "https://default.test" {
		t.Fatalf("inherit override did not use defaults: %+v", got)
	}
	if got := ResolveComputeTextRoute(&ComputeTextRouteConfig{Mode: ComputeTextRouteLocal}, defaults); got != nil {
		t.Fatalf("local override must resolve to local, got %+v", got)
	}
	if got := ResolveComputeTextRoute(custom, defaults); got == nil ||
		got.Targets[0].NodeOrigin != "https://custom.test" {
		t.Fatalf("custom override did not win: %+v", got)
	}
	if got := ResolveComputeTextRoute(nil, nil); got != nil {
		t.Fatalf("no default must resolve to local, got %+v", got)
	}
}
