package types

// ComputeTextRouteMode controls how a knowledge base resolves its compute-node
// text inference route.
type ComputeTextRouteMode string

const (
	// ComputeTextRouteInherit uses the deployment-level default route.
	ComputeTextRouteInherit ComputeTextRouteMode = "inherit"
	// ComputeTextRouteLocal forces the knowledge base to use its local model.
	ComputeTextRouteLocal ComputeTextRouteMode = "local"
	// ComputeTextRouteCustom uses the targets stored on the knowledge base.
	ComputeTextRouteCustom ComputeTextRouteMode = "custom"
)

const (
	// ComputeTextPurposeSummary is the deployment default used by document summaries.
	ComputeTextPurposeSummary = "summary"
	// ComputeTextPurposeQuestion is the deployment default used by question generation.
	ComputeTextPurposeQuestion = "question"

	// MaxComputeTextTargets is the maximum number of ordered inference targets.
	MaxComputeTextTargets = 8
)

// ComputeTextDefaults holds deployment-level defaults for text inference tasks.
// Empty task entries mean the knowledge base falls back to its local model.
type ComputeTextDefaults struct {
	Summary  *ComputeTextRouteConfig `json:"summary,omitempty"`
	Question *ComputeTextRouteConfig `json:"question,omitempty"`
}

// Clone returns a deep copy of the deployment defaults.
func (d *ComputeTextDefaults) Clone() *ComputeTextDefaults {
	if d == nil {
		return nil
	}
	return &ComputeTextDefaults{
		Summary:  d.Summary.Clone(),
		Question: d.Question.Clone(),
	}
}

// Route returns the default route for the given purpose.
func (d *ComputeTextDefaults) Route(purpose string) *ComputeTextRouteConfig {
	if d == nil {
		return nil
	}
	switch purpose {
	case ComputeTextPurposeSummary:
		return d.Summary.Clone()
	case ComputeTextPurposeQuestion:
		return d.Question.Clone()
	default:
		return nil
	}
}

// EffectiveMode returns the normalized route mode. Legacy configs with
// targets are custom; legacy empty configs inherit the deployment default.
func (c *ComputeTextRouteConfig) EffectiveMode() ComputeTextRouteMode {
	if c == nil {
		return ComputeTextRouteInherit
	}
	switch c.Mode {
	case ComputeTextRouteInherit, ComputeTextRouteLocal, ComputeTextRouteCustom:
		return c.Mode
	}
	if c.HasTargets() {
		return ComputeTextRouteCustom
	}
	return ComputeTextRouteInherit
}

// IsInherit reports whether the route uses the deployment default.
func (c *ComputeTextRouteConfig) IsInherit() bool {
	return c.EffectiveMode() == ComputeTextRouteInherit
}

// IsLocal reports whether the route explicitly forces local inference.
func (c *ComputeTextRouteConfig) IsLocal() bool {
	return c.EffectiveMode() == ComputeTextRouteLocal
}

// IsCustom reports whether the route explicitly selects compute-node targets.
func (c *ComputeTextRouteConfig) IsCustom() bool {
	return c.EffectiveMode() == ComputeTextRouteCustom
}

// ResolveComputeTextRoute applies the knowledge-base route on top of the
// deployment default. It returns nil when local inference should be used.
func ResolveComputeTextRoute(
	override *ComputeTextRouteConfig,
	defaultRoute *ComputeTextRouteConfig,
) *ComputeTextRouteConfig {
	if override != nil {
		switch override.EffectiveMode() {
		case ComputeTextRouteLocal:
			return nil
		case ComputeTextRouteCustom:
			route := override.Clone()
			route.Mode = ComputeTextRouteCustom
			return route
		}
	}
	if defaultRoute == nil || !defaultRoute.HasTargets() {
		return nil
	}
	route := defaultRoute.Clone()
	route.Mode = ComputeTextRouteCustom
	return route
}
