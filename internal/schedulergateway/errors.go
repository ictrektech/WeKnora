package schedulergateway

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
)

const (
	ErrCodeModelNotInstalled    = "SCHEDULER_MODEL_NOT_INSTALLED"
	ErrCodeCatalogInitializing  = "SCHEDULER_CATALOG_INITIALIZING"
	ErrCodeUpstreamUnavailable  = "SCHEDULER_UPSTREAM_UNAVAILABLE"
	ErrCodeBindingRequired      = "SCHEDULER_BINDING_REQUIRED"
)

// ModelUnavailableError is returned when a model row exists in HybRAG (for
// example a built-in V-Scheduler model preserved for historical KBs) but is
// not currently published/ready in V-Scheduler.
type ModelUnavailableError struct {
	ModelID   string
	ModelName string
	ModelType types.ModelType
	Cause     error
}

func (e *ModelUnavailableError) Error() string {
	if translated, ok := TranslateError(e, e.ModelName, e.ModelType); ok {
		return translated.MessageZh
	}
	return fmt.Sprintf("model %s is not ready in V-Scheduler", NativeModelName(e.ModelName))
}

func (e *ModelUnavailableError) Unwrap() error {
	return e.Cause
}

// UserError carries both actionable user-facing messages (zh-CN and en-US) and
// the preserved original diagnostic text for logs / collapsible technical panels.
type UserError struct {
	Code      string `json:"code"`
	ModelName string `json:"model_name,omitempty"`
	MessageZh string `json:"message_zh"`
	MessageEn string `json:"message_en"`
	ActionZh  string `json:"action_zh"`
	ActionEn  string `json:"action_en"`
	RawError  string `json:"raw_error"`
}

// NativeModelName strips V-Scheduler role prefixes like
// "v-scheduler/ollama-embedding/bge-m3:latest" -> "bge-m3:latest".
func NativeModelName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "v-scheduler/") {
		parts := strings.SplitN(trimmed, "/", 3)
		if len(parts) == 3 && parts[2] != "" {
			return parts[2]
		}
	}
	if strings.HasPrefix(trimmed, "model-hub/") {
		rest := strings.TrimPrefix(trimmed, "model-hub/")
		if rest != "" {
			return rest
		}
	}
	return trimmed
}

func roleLabels(modelType types.ModelType, rawName string) (zhLabel, enLabel string) {
	switch modelType {
	case types.ModelTypeEmbedding:
		return "向量模型", "Embedding model"
	case types.ModelTypeRerank:
		return "重排模型", "Rerank model"
	case types.ModelTypeKnowledgeQA:
		return "对话模型", "Chat model"
	case types.ModelTypeVLLM:
		return "视觉模型", "Vision model"
	case types.ModelTypeASR:
		return "语音模型", "ASR model"
	}
	lower := strings.ToLower(rawName)
	switch {
	case strings.Contains(lower, "ollama-embedding") || strings.Contains(lower, "bge-m3") || strings.Contains(lower, "embed"):
		return "向量模型", "Embedding model"
	case strings.Contains(lower, "ollama-rerank") || strings.Contains(lower, "rerank"):
		return "重排模型", "Rerank model"
	case strings.Contains(lower, "ollama-qa"):
		return "对话模型", "Chat model"
	default:
		return "模型", "Model"
	}
}

// TranslateError recognizes V-Scheduler / unavailable-model errors and returns
// a structured UserError with localized actionable guidance while preserving
// the original diagnostic string in RawError.
func TranslateError(err error, modelName string, modelType types.ModelType) (UserError, bool) {
	if err == nil {
		return UserError{}, false
	}

	var unavail *ModelUnavailableError
	if errors.As(err, &unavail) {
		if modelName == "" {
			modelName = unavail.ModelName
		}
		if modelType == "" {
			modelType = unavail.ModelType
		}
		raw := "model status is unavailable (not published in V-Scheduler /v1/models)"
		if unavail.Cause != nil {
			raw = unavail.Cause.Error()
		}
		return buildNotInstalledError(modelName, modelType, raw), true
	}

	raw := strings.TrimSpace(err.Error())
	lower := strings.ToLower(raw)

	switch {
	case strings.Contains(lower, "scheduler gateway binding required"):
		native := NativeModelName(modelName)
		zhRole, enRole := roleLabels(modelType, modelName)
		subjectZh := zhRole
		subjectEn := enRole
		if native != "" {
			subjectZh = fmt.Sprintf("%s %s", zhRole, native)
			subjectEn = fmt.Sprintf("%s %s", enRole, native)
		}
		return UserError{
			Code:      ErrCodeBindingRequired,
			ModelName: native,
			MessageZh: fmt.Sprintf("%s 尚未完成 V-Scheduler 网关绑定，请等待自动绑定完成或在 V-Scheduler 中检查应用绑定状态后重试。", subjectZh),
			MessageEn: fmt.Sprintf("%s is not bound to the V-Scheduler gateway yet. Wait for automatic binding or check app binding status in V-Scheduler and retry.", subjectEn),
			ActionZh:  "打开 V-Scheduler 检查 HybRAG 绑定状态，完成后返回重新检查。",
			ActionEn:  "Open V-Scheduler to verify HybRAG binding status, then return and recheck.",
			RawError:  raw,
		}, true

	case strings.Contains(lower, "model_catalog_initializing") || strings.Contains(lower, "model catalog is initializing"):
		native := NativeModelName(modelName)
		zhRole, enRole := roleLabels(modelType, modelName)
		subjectZh := zhRole
		subjectEn := enRole
		if native != "" {
			subjectZh = fmt.Sprintf("%s %s", zhRole, native)
			subjectEn = fmt.Sprintf("%s %s", enRole, native)
		}
		return UserError{
			Code:      ErrCodeCatalogInitializing,
			ModelName: native,
			MessageZh: fmt.Sprintf("%s 正在初始化模型目录，请稍候片刻后重试。", subjectZh),
			MessageEn: fmt.Sprintf("%s catalog is initializing in V-Scheduler. Please wait a moment and retry.", subjectEn),
			ActionZh:  "等待 V-Scheduler 完成启动与模型发现后重试。",
			ActionEn:  "Wait for V-Scheduler startup and model discovery to finish, then retry.",
			RawError:  raw,
		}, true

	case strings.Contains(lower, "upstream_unavailable") || strings.Contains(lower, "upstream is not ready") || strings.Contains(lower, "built-in inference backend is unavailable"):
		native := NativeModelName(modelName)
		zhRole, enRole := roleLabels(modelType, modelName)
		subjectZh := zhRole
		subjectEn := enRole
		if native != "" {
			subjectZh = fmt.Sprintf("%s %s", zhRole, native)
			subjectEn = fmt.Sprintf("%s %s", enRole, native)
		}
		return UserError{
			Code:      ErrCodeUpstreamUnavailable,
			ModelName: native,
			MessageZh: fmt.Sprintf("%s 对应的推理服务暂不可用，请在 V-Scheduler 中检查服务健康状态后重试。", subjectZh),
			MessageEn: fmt.Sprintf("The inference backend for %s is temporarily unavailable. Check its health in V-Scheduler and retry.", subjectEn),
			ActionZh:  "在 V-Scheduler 中检查推理后端健康状态，恢复后重试。",
			ActionEn:  "Check inference backend health in V-Scheduler and retry once healthy.",
			RawError:  raw,
		}, true

	case strings.Contains(lower, "unknown model or upstream") ||
		(strings.Contains(lower, "not_found") && (strings.Contains(lower, "v-scheduler") || strings.Contains(lower, "model") || strings.HasPrefix(modelName, "v-scheduler/"))) ||
		(strings.Contains(lower, "status code: 404") && strings.HasPrefix(modelName, "v-scheduler/")):
		return buildNotInstalledError(modelName, modelType, raw), true
	}

	return UserError{}, false
}

func buildNotInstalledError(modelName string, modelType types.ModelType, raw string) UserError {
	native := NativeModelName(modelName)
	zhRole, enRole := roleLabels(modelType, modelName)
	subjectZh := zhRole
	subjectEn := enRole
	if native != "" {
		subjectZh = fmt.Sprintf("%s %s", zhRole, native)
		subjectEn = fmt.Sprintf("%s %s", enRole, native)
	}
	return UserError{
		Code:      ErrCodeModelNotInstalled,
		ModelName: native,
		MessageZh: fmt.Sprintf("%s 尚未安装或未就绪，请在 V-Scheduler 中下载该模型后重试。", subjectZh),
		MessageEn: fmt.Sprintf("%s is not installed or ready yet. Download it in V-Scheduler and retry.", subjectEn),
		ActionZh:  "前往 V-Scheduler 下载或启用该模型，完成后返回模型管理页点击「重新检查」。",
		ActionEn:  "Download or enable this model in V-Scheduler, then click Recheck in Model Settings.",
		RawError:  raw,
	}
}
