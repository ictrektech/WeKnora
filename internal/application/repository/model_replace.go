package repository

import (
	"context"
	"slices"
	"strings"

	"github.com/Tencent/WeKnora/internal/database/dialect"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ModelUsageStore keeps the snapshot, targeted writes and deletion on one connection.
type ModelUsageStore struct{ db *gorm.DB }

func NewModelUsageStore(db *gorm.DB) *ModelUsageStore { return &ModelUsageStore{db} }

// Source also accepts inactive models so references can be moved off a retired endpoint.
func (s *ModelUsageStore) Source(ctx context.Context, id string) (*types.Model, error) {
	return NewModelRepository(s.db).GetByID(ctx, types.MustTenantIDFromContext(ctx), id)
}

type ModelReplacement struct {
	TargetID     string                  `json:"target_id" binding:"required"`
	DeleteSource bool                    `json:"delete_source"`
	Selected     types.ModelUsageDetails `json:"selected"`
}

func (s *ModelUsageStore) List(ctx context.Context, id string) (types.ModelUsageDetails, error) {
	return s.list(ctx, id, false)
}

func (s *ModelUsageStore) list(ctx context.Context, id string, lockRows bool) (types.ModelUsageDetails, error) {
	db := s.db.WithContext(ctx)
	if lockRows {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"}).Session(&gorm.Session{})
	}
	tenant := types.MustTenantIDFromContext(ctx)
	var d types.ModelUsageDetails
	var err error
	d.KnowledgeBases, err = (&knowledgeBaseRepository{db}).listModelUsages(ctx, tenant, id, -1)
	if err != nil {
		return d, err
	}
	d.Agents, err = (&customAgentRepository{db}).listModelUsages(ctx, tenant, id, -1)
	if err != nil {
		return d, err
	}
	d.KnowledgeBaseTotal, err = NewKnowledgeBaseRepository(s.db).CountByModelID(ctx, tenant, id)
	if err != nil {
		return d, err
	}
	d.AgentTotal = int64(len(d.Agents))
	var workspace types.Tenant
	if err = db.Select("id", "memory_config").First(&workspace, "id = ?", tenant).Error; err != nil {
		return d, err
	}
	d.LongTermMemory.Bindings = []types.ModelUsageBinding{}
	if m := workspace.MemoryConfig; m != nil {
		if strings.TrimSpace(m.EmbeddingModelID) == id {
			d.LongTermMemory.Bindings = append(d.LongTermMemory.Bindings, types.ModelUsageBindingEmbeddingModel)
		}
		if strings.TrimSpace(m.ExtractModelID) == id {
			d.LongTermMemory.Bindings = append(d.LongTermMemory.Bindings, types.ModelUsageBindingExtractModel)
		}
	}
	return d, nil
}

// Only these server-defined paths can be modified. Preserve unknown JSON siblings.
type bindingPath struct {
	column, path string
	kind         types.ModelType
}

var kbPaths = map[types.ModelUsageBinding]bindingPath{
	types.ModelUsageBindingSummaryModel:         {"summary_model_id", "", types.ModelTypeKnowledgeQA},
	types.ModelUsageBindingQuestionModel:        {"question_generation_config", "model_id", types.ModelTypeKnowledgeQA},
	types.ModelUsageBindingWikiSynthesisModel:   {"wiki_config", "synthesis_model_id", types.ModelTypeKnowledgeQA},
	types.ModelUsageBindingAutoTagModel:         {"auto_tag_config", "model_id", types.ModelTypeKnowledgeQA},
	types.ModelUsageBindingImageProcessingModel: {"image_processing_config", "model_id", types.ModelTypeVLLM},
	types.ModelUsageBindingVLMModel:             {"vlm_config", "model_id", types.ModelTypeVLLM},
	types.ModelUsageBindingASRModel:             {"asr_config", "model_id", types.ModelTypeASR},
}
var agentPaths = map[types.ModelUsageBinding]bindingPath{
	types.ModelUsageBindingChatModel:            {"config", "model_id", types.ModelTypeKnowledgeQA},
	types.ModelUsageBindingQueryUnderstandModel: {"config", "query_understand_model_id", types.ModelTypeKnowledgeQA},
	types.ModelUsageBindingFollowUpModel:        {"config", "question_suggestions.follow_ups.model_id", types.ModelTypeKnowledgeQA},
	types.ModelUsageBindingVLMModel:             {"config", "vlm_model_id", types.ModelTypeVLLM},
	types.ModelUsageBindingRerankModel:          {"config", "rerank_model_id", types.ModelTypeRerank},
	types.ModelUsageBindingASRModel:             {"config", "asr_model_id", types.ModelTypeASR},
}

func writeBindings(db *gorm.DB, bindings []types.ModelUsageBinding, paths map[types.ModelUsageBinding]bindingPath, target *types.Model) error {
	updates := map[string]any{}
	for _, b := range bindings {
		p, ok := paths[b]
		if !ok || !target.SupportsType(p.kind) {
			return apperrors.NewBadRequestError("Incompatible model for " + string(b))
		}
		if p.path == "" {
			updates[p.column] = target.ID
			continue
		}
		base := updates[p.column]
		if base == nil {
			base = clause.Column{Name: p.column}
		}
		if dialect.IsPostgres(db) {
			updates[p.column] = gorm.Expr("jsonb_set((?)::jsonb, ?::text[], to_jsonb(?::text), false)", base, "{"+strings.ReplaceAll(p.path, ".", ",")+"}", target.ID)
		} else {
			updates[p.column] = gorm.Expr("json_set(?, ?, ?)", base, "$."+p.path, target.ID)
		}
	}
	result := db.Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return staleUsage()
	}
	return nil
}

func staleUsage() error {
	return apperrors.NewConflictError("Model references changed. Refresh and review the selection.")
}

func replaceRows(db *gorm.DB, current, selected []types.ModelUsageResource, paths map[types.ModelUsageBinding]bindingPath, target *types.Model) error {
	available := make(map[string][]types.ModelUsageBinding, len(current))
	for _, row := range current {
		available[row.ID] = row.Bindings
	}
	for _, row := range selected {
		bindings, ok := available[row.ID]
		if !ok || !slices.Equal(bindings, row.Bindings) {
			return staleUsage()
		}
		delete(available, row.ID)
		if err := writeBindings(db.Session(&gorm.Session{}).Where("id = ?", row.ID), bindings, paths, target); err != nil {
			return err
		}
	}
	return nil
}

func (s *ModelUsageStore) Replace(ctx context.Context, id string, req ModelReplacement) error {
	tenant := types.MustTenantIDFromContext(ctx)
	selected := req.Selected
	if id == "" || id == req.TargetID || req.TargetID == "" ||
		len(selected.KnowledgeBases)+len(selected.Agents)+len(selected.LongTermMemory.Bindings) == 0 {
		return apperrors.NewBadRequestError("Choose a different model and at least one reference")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		lock := clause.Locking{Strength: "UPDATE"}
		var models []types.Model
		uid, _ := types.UserIDFromContext(ctx)
		// Acquire both model locks in stable order, including for opposite migrations.
		err := tx.Clauses(lock).Where("id IN ?", []string{id, req.TargetID}).
			Where("(tenant_id = ? OR is_builtin = true)", tenant).
			Where("(owner_user_id = '' OR owner_user_id = ? OR is_builtin = true)", uid).
			Order("id").Find(&models).Error
		if err != nil {
			return err
		}
		if len(models) != 2 {
			return apperrors.NewNotFoundError("Model not found")
		}
		src, dst := &models[0], &models[1]
		if src.ID != id {
			src, dst = dst, src
		}
		if req.DeleteSource && src.IsBuiltin {
			return apperrors.NewBadRequestError("Cannot delete a built-in model")
		}
		if dst.Status != types.ModelStatusActive || dst.Type != src.Type || dst.Type == types.ModelTypeEmbedding ||
			(dst.OwnerUserID != "" && src.OwnerUserID != dst.OwnerUserID) {
			return apperrors.NewBadRequestError("Choose an active compatible model with the same or broader visibility")
		}
		current, err := NewModelUsageStore(tx).list(ctx, id, true)
		if err != nil {
			return err
		}
		if err = replaceRows(tx.Model(&types.KnowledgeBase{}).Where("tenant_id = ?", tenant), current.KnowledgeBases, selected.KnowledgeBases, kbPaths, dst); err != nil {
			return err
		}
		if err = replaceRows(tx.Model(&types.CustomAgent{}).Where("tenant_id = ?", tenant), current.Agents, selected.Agents, agentPaths, dst); err != nil {
			return err
		}
		if len(selected.LongTermMemory.Bindings) > 0 {
			if !slices.Equal(current.LongTermMemory.Bindings, selected.LongTermMemory.Bindings) {
				return staleUsage()
			}
			err = writeBindings(tx.Model(&types.Tenant{}).Where("id = ?", tenant), current.LongTermMemory.Bindings, map[types.ModelUsageBinding]bindingPath{
				types.ModelUsageBindingExtractModel: {"memory_config", "extract_model_id", types.ModelTypeKnowledgeQA},
			}, dst)
			if err != nil {
				return err
			}
		}
		if !req.DeleteSource {
			return nil
		}
		// Count independently of projection and list limits, just like ordinary deletion.
		k, err := NewKnowledgeBaseRepository(tx).CountByModelID(ctx, tenant, id)
		if err != nil {
			return err
		}
		a, err := NewCustomAgentRepository(tx).CountByModelID(ctx, tenant, id)
		if err != nil {
			return err
		}
		if k+a > 0 {
			return staleUsage()
		}
		var workspace types.Tenant
		if err = tx.Select("id", "memory_config").First(&workspace, "id = ?", tenant).Error; err != nil {
			return err
		}
		if m := workspace.MemoryConfig; m != nil && (strings.TrimSpace(m.EmbeddingModelID) == id || strings.TrimSpace(m.ExtractModelID) == id) {
			return staleUsage()
		}
		return NewModelRepository(tx).Delete(ctx, tenant, id)
	})
}
