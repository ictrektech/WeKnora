package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/models/rerank"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type archiveTestTemplates struct{ interfaces.ArchiveRepository }

func (archiveTestTemplates) ArchiveTemplates(context.Context, uint64) ([]types.ArchiveTemplate, error) {
	return []types.ArchiveTemplate{
		{ID: "new", Name: "Loan", Version: 2, Definition: `{"fields":[{"name":"amount","required":true}]}`},
		{ID: "old", Name: "Loan", Version: 1, Definition: `{"fields":[{"name":"device","required":true}]}`},
	}, nil
}
func (archiveTestTemplates) GetSettings(context.Context, uint64) (*types.ArchiveSettings, error) {
	return &types.ArchiveSettings{ManagedKnowledgeBaseID: "kb", TextModelID: "active"}, nil
}

type archiveTestModels struct {
	interfaces.ModelService
	response string
}
type archiveChatBase interface{ chat.Chat }
type archiveTestChat struct {
	archiveChatBase
	response string
}

func (m archiveTestModels) ListModels(context.Context) ([]*types.Model, error) {
	return []*types.Model{{ID: "active", Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive}}, nil
}
func (m archiveTestModels) GetChatModel(context.Context, string) (chat.Chat, error) {
	return archiveTestChat{response: m.response}, nil
}
func (m archiveTestChat) Chat(context.Context, []chat.Message, *chat.ChatOptions) (*types.ChatResponse, error) {
	return &types.ChatResponse{Content: m.response}, nil
}
func TestArchiveTemplateVersionAndEvidence(t *testing.T) {
	doc := &types.ArchiveDocument{TenantID: 1, ID: "record", TemplateID: "old", ExtractedText: "device SN-1"}
	svc := smartArchiveService{repo: archiveTestTemplates{}, models: archiveTestModels{response: `{"name":"Loan","values":{"device":{"value":"SN-1","quote":"device SN-1","confidence":0.95}}}`}}
	fields := map[string]string{}
	var ev []*types.ArchiveFieldEvidence
	require.Empty(t, svc.enrichFields(context.Background(), doc, fields, &ev))
	require.Equal(t, "old", doc.TemplateID)
	require.Equal(t, "SN-1", fields["device"])
	require.Len(t, ev, 1)
	fields = map[string]string{}
	ev = nil
	doc.ExtractedText = "device not specified"
	require.NotEmpty(t, svc.enrichFields(context.Background(), doc, fields, &ev))
	require.Empty(t, fields)
	require.Empty(t, ev)
	doc.TemplateID = ""
	require.NotEmpty(t, svc.enrichFields(context.Background(), doc, fields, &ev))
	require.Equal(t, "new", doc.TemplateID)
	_, err := svc.ArchiveAnswer(context.Background(), 1, "ask", "test", nil)
	require.ErrorIs(t, err, ErrArchiveNotFound)
}

type archiveRerankFailRepo struct{ interfaces.ArchiveRepository }

func (archiveRerankFailRepo) GetSettings(context.Context, uint64) (*types.ArchiveSettings, error) {
	return &types.ArchiveSettings{ManagedKnowledgeBaseID: "kb", AssistantModelID: "active", RerankModelID: "broken-rerank"}, nil
}

type archiveRerankFailModels struct{ archiveTestModels }

func (archiveRerankFailModels) GetRerankModel(context.Context, string) (rerank.Reranker, error) {
	return nil, errors.New("rerank unavailable")
}

func TestArchiveAnswerFallsBackWhenRerankFails(t *testing.T) {
	svc := smartArchiveService{
		repo:   archiveRerankFailRepo{},
		models: archiveRerankFailModels{archiveTestModels{response: "ok [1]"}},
	}
	docs := []*types.ArchiveDocument{{ID: "d1", Title: "Contract", ExtractedText: "amount 100"}}
	ans, err := svc.ArchiveAnswer(context.Background(), 1, "ask", "amount", docs)
	require.NoError(t, err)
	require.Equal(t, "ok [1]", ans)
}
