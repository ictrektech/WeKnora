package service

import (
	"github.com/Tencent/WeKnora/internal/types"
)

type computeTextDefaultsProvider interface {
	TextDefault(purpose string) *types.ComputeTextRouteConfig
}

func (s *knowledgeService) computeTextDefault(purpose string) *types.ComputeTextRouteConfig {
	provider, ok := s.documentReader.(computeTextDefaultsProvider)
	if !ok {
		return nil
	}
	return provider.TextDefault(purpose)
}

func (s *knowledgeService) effectiveSummaryComputeRoute(
	kb *types.KnowledgeBase,
) *types.ComputeTextRouteConfig {
	var override *types.ComputeTextRouteConfig
	if kb != nil {
		override = kb.SummaryComputeConfig
	}
	return types.ResolveComputeTextRoute(
		override,
		s.computeTextDefault(types.ComputeTextPurposeSummary),
	)
}

func (s *knowledgeService) effectiveQuestionComputeRoute(
	override *types.ComputeTextRouteConfig,
) *types.ComputeTextRouteConfig {
	return types.ResolveComputeTextRoute(
		override,
		s.computeTextDefault(types.ComputeTextPurposeQuestion),
	)
}
