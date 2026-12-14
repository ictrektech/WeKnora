package docparser

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	docclient "github.com/Tencent/WeKnora/docreader/client"
	"github.com/Tencent/WeKnora/docreader/proto"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	ComputeNodeLocal        = "local"
	localComputeStrategy    = "order"
	rotateComputeStrategy   = "rotate"
	weightedComputeStrategy = "weight"
	maxComputeNodes         = 16
	ComputeProbeTimeout     = 12 * time.Second
)

var (
	computeProbeTimeout     = ComputeProbeTimeout
	computeProbeMaxAttempts = 2
	computeProbeRetryDelay  = 250 * time.Millisecond
)

var (
	ErrComputeRoutingConflict = errors.New("routing settings changed; reload and try again")
	ErrInvalidComputeRouting  = errors.New("invalid DocReader routing settings")
)

type ComputeNode struct {
	Origin             string                 `json:"origin"`
	Enabled            *bool                  `json:"enabled,omitempty"`
	Token              string                 `json:"token,omitempty"`
	Fingerprint        string                 `json:"fingerprint,omitempty"`
	Weight             int                    `json:"weight"`
	DocumentProcessing bool                   `json:"document_processing,omitempty"`
	TextModels         []ComputeTextModelInfo `json:"text_models,omitempty"`
}

func boolPtr(v bool) *bool { return &v }

func (n ComputeNode) IsEnabled() bool {
	return n.Enabled == nil || *n.Enabled
}

type ComputeRoutingConfig struct {
	Revision     uint64                     `json:"revision"`
	Enabled      bool                       `json:"enabled"`
	Strategy     string                     `json:"strategy"`
	Nodes        []ComputeNode              `json:"nodes"`
	TextDefaults *types.ComputeTextDefaults `json:"text_defaults,omitempty"`
}

type ComputeNodeInfo struct {
	Component    string                   `json:"component"`
	Origin       string                   `json:"origin"`
	Version      string                   `json:"version"`
	Engines      []types.ParserEngineInfo `json:"engines"`
	Capabilities []string                 `json:"capabilities,omitempty"`
	TextModels   []ComputeTextModelInfo   `json:"text_models,omitempty"`
}

// ComputeTextNodeModels exposes a paired node's authorized text inference
// models to workspace users without leaking routing credentials.
type ComputeTextNodeModels struct {
	Origin string                 `json:"origin"`
	Models []ComputeTextModelInfo `json:"models"`
}

// ComputeRouter wraps the installed DocReader client. Native and external
// parsers selected by the parser registry continue to use their own transports.
type ComputeRouter struct {
	interfaces.DocumentReader
	path           string
	mu             sync.Mutex
	config         ComputeRoutingConfig
	scores         map[string]int
	documentScores map[string]int
	rotation       *computeRotation
	Sharing        *ComputeSharing
}

type computeRotation struct {
	mu                   sync.Mutex
	nextParsePosition    int
	nextDocumentPosition int
}

func NewComputeRouter(local interfaces.DocumentReader, path string) (*ComputeRouter, error) {
	r := &ComputeRouter{
		DocumentReader: local, path: path, scores: make(map[string]int), documentScores: make(map[string]int),
		config:   ComputeRoutingConfig{Strategy: localComputeStrategy, Nodes: []ComputeNode{}},
		rotation: &computeRotation{},
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &r.config); err != nil {
		return nil, fmt.Errorf("invalid saved DocReader routing file")
	}
	r.config, err = normalizeComputeConfig(r.config, nil)
	if err != nil {
		return nil, err
	}
	r.config.TextDefaults, err = normalizeComputeTextDefaults(r.config.TextDefaults, r.config.Nodes, nil, false)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (r *ComputeRouter) Config() ComputeRoutingConfig {
	cfg := r.snapshot()
	for i := range cfg.Nodes {
		cfg.Nodes[i].Token = ""
	}
	cfg.TextDefaults = cfg.TextDefaults.Clone()
	return cfg
}

func (r *ComputeRouter) GetVersionInfo(ctx context.Context) (string, string, error) {
	if reader, ok := r.DocumentReader.(*GRPCDocumentReader); ok {
		return reader.GetVersionInfo(ctx)
	}
	return "", "", errNotConnected
}

func (r *ComputeRouter) snapshot() ComputeRoutingConfig {
	cfg, _ := r.snapshotWithRotation()
	return cfg
}

func (r *ComputeRouter) snapshotWithRotation() (ComputeRoutingConfig, *computeRotation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cfg := r.config
	cfg.Nodes = append(make([]ComputeNode, 0, len(cfg.Nodes)), cfg.Nodes...)
	cfg.TextDefaults = cfg.TextDefaults.Clone()
	return cfg, r.rotation
}

// TextDefaults returns a copy of the deployment-level text inference defaults.
func (r *ComputeRouter) TextDefaults() *types.ComputeTextDefaults {
	return r.snapshot().TextDefaults
}

// TextDefault returns the deployment default for one text inference purpose.
func (r *ComputeRouter) TextDefault(purpose string) *types.ComputeTextRouteConfig {
	return r.snapshot().TextDefaults.Route(purpose)
}

func (r *ComputeRouter) Save(config ComputeRoutingConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if config.Revision != r.config.Revision {
		return ErrComputeRoutingConflict
	}
	previousTokens := make(map[string]string, len(r.config.Nodes))
	previousTextModels := make(map[string][]ComputeTextModelInfo, len(r.config.Nodes))
	previousTextDefaults := r.config.TextDefaults.Clone()
	for _, node := range r.config.Nodes {
		previousTokens[node.Origin] = node.Token
		if len(node.TextModels) > 0 {
			copied := make([]ComputeTextModelInfo, len(node.TextModels))
			copy(copied, node.TextModels)
			previousTextModels[node.Origin] = copied
		}
	}
	rawTextDefaults := config.TextDefaults
	config, err := normalizeComputeConfig(config, previousTokens)
	if err != nil {
		return err
	}
	for i := range config.Nodes {
		if config.Nodes[i].Origin == ComputeNodeLocal {
			config.Nodes[i].TextModels = nil
			continue
		}
		if len(config.Nodes[i].TextModels) == 0 {
			if cached, ok := previousTextModels[config.Nodes[i].Origin]; ok {
				config.Nodes[i].TextModels = cached
			}
		}
	}
	if len(config.Nodes) > 0 {
		if rawTextDefaults == nil {
			config.TextDefaults = previousTextDefaults
		}
		config.TextDefaults, err = normalizeComputeTextDefaults(config.TextDefaults, config.Nodes, previousTextDefaults, true)
		if err != nil {
			return err
		}
	} else {
		config.TextDefaults = nil
	}
	config.Revision++
	if err := writeComputeConfig(r.path, config); err != nil {
		return err
	}
	r.config = config
	clear(r.scores)
	clear(r.documentScores)
	// In-flight reads keep the rotation associated with their configuration.
	r.rotation = &computeRotation{}
	return nil
}

func writeComputeConfig(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".docreader-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func normalizeComputeConfig(cfg ComputeRoutingConfig, tokens map[string]string) (ComputeRoutingConfig, error) {
	switch cfg.Strategy {
	case localComputeStrategy, rotateComputeStrategy, weightedComputeStrategy:
	default:
		return cfg, fmt.Errorf("%w: strategy must be order, rotate or weight", ErrInvalidComputeRouting)
	}
	remoteCount := 0
	hasExplicitNodeEnabled := false
	for _, node := range cfg.Nodes {
		if node.Origin != ComputeNodeLocal {
			remoteCount++
		}
		if node.Enabled != nil {
			hasExplicitNodeEnabled = true
		}
	}
	if remoteCount > maxComputeNodes || (cfg.Enabled && len(cfg.Nodes) == 0) {
		return cfg, fmt.Errorf("%w: configure 1–%d nodes when enabled", ErrInvalidComputeRouting, maxComputeNodes)
	}
	normalized := make([]ComputeNode, 0, len(cfg.Nodes))
	seen := make(map[string]bool, len(cfg.Nodes))
	for _, node := range cfg.Nodes {
		node, err := normalizeComputeNode(node, tokens)
		if err != nil {
			return cfg, err
		}
		if seen[node.Origin] {
			return cfg, fmt.Errorf("%w: duplicate DocReader origin", ErrInvalidComputeRouting)
		}
		seen[node.Origin] = true
		normalized = append(normalized, node)
	}
	cfg.Nodes = normalized
	if remoteCount == 0 {
		cfg.Enabled = false
		cfg.TextDefaults = nil
		return cfg, nil
	}

	// Backward compatibility: a legacy config with enabled=false and no per-node
	// enabled flags represents "local only" while keeping paired remote nodes.
	legacyLocalOnly := !cfg.Enabled && !hasExplicitNodeEnabled
	hasLocal := false
	for i := range cfg.Nodes {
		if cfg.Nodes[i].Origin == ComputeNodeLocal {
			hasLocal = true
			if cfg.Nodes[i].Enabled == nil {
				cfg.Nodes[i].Enabled = boolPtr(true)
			}
			continue
		}
		if cfg.Nodes[i].Enabled == nil {
			cfg.Nodes[i].Enabled = boolPtr(!legacyLocalOnly)
		}
	}
	if !hasLocal {
		cfg.Nodes = append(cfg.Nodes, ComputeNode{
			Origin:  ComputeNodeLocal,
			Enabled: boolPtr(true),
			Weight:  1,
		})
	}

	enabledCount := 0
	enabledRemoteCount := 0
	for _, node := range cfg.Nodes {
		if node.IsEnabled() {
			enabledCount++
			if node.Origin != ComputeNodeLocal {
				enabledRemoteCount++
			}
		}
	}
	if enabledCount == 0 {
		return cfg, fmt.Errorf("%w: enable at least one node", ErrInvalidComputeRouting)
	}
	cfg.Enabled = enabledRemoteCount > 0
	return cfg, nil
}

func normalizeComputeNode(node ComputeNode, tokens map[string]string) (ComputeNode, error) {
	if node.Weight < 1 || node.Weight > 100 {
		return node, fmt.Errorf("%w: node weight must be 1–100", ErrInvalidComputeRouting)
	}
	if node.Origin == ComputeNodeLocal {
		if node.Token != "" || node.Fingerprint != "" {
			return node, fmt.Errorf("%w: local node cannot have credentials", ErrInvalidComputeRouting)
		}
		node.DocumentProcessing = false
		node.TextModels = nil
		return node, nil
	}
	origin, err := url.Parse(strings.TrimSpace(node.Origin))
	if err != nil || origin.Scheme != "https" || origin.User != nil || origin.RawQuery != "" ||
		origin.ForceQuery || origin.Fragment != "" || (origin.Path != "" && origin.Path != "/") {
		return node, fmt.Errorf("%w: enter an HTTPS VOS origin without a path", ErrInvalidComputeRouting)
	}
	host := strings.ToLower(strings.TrimSuffix(origin.Hostname(), "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.Contains(host, "%") {
		return node, fmt.Errorf("%w: enter a reachable VOS host", ErrInvalidComputeRouting)
	}
	if ip, err := netip.ParseAddr(host); err == nil && (!ip.Unmap().IsGlobalUnicast() || ip.Unmap().IsLoopback()) {
		return node, fmt.Errorf("%w: enter a reachable VOS host", ErrInvalidComputeRouting)
	}
	port := origin.Port()
	if port == "" {
		port = "443"
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return node, fmt.Errorf("%w: invalid HTTPS port", ErrInvalidComputeRouting)
	}
	node.Origin = "https://" + net.JoinHostPort(host, strconv.Itoa(number))
	if node.Token == "" {
		node.Token = tokens[node.Origin]
	}
	if len(node.Token) < 16 || len(node.Token) > 512 || strings.ContainsFunc(node.Token, func(c rune) bool {
		return c <= ' ' || c >= 127
	}) {
		return node, fmt.Errorf("%w: node token must be 16–512 printable ASCII characters without spaces", ErrInvalidComputeRouting)
	}
	node.Fingerprint = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(node.Fingerprint), ":", ""))
	if node.Fingerprint != "" {
		if pin, err := hex.DecodeString(node.Fingerprint); err != nil || len(pin) != 32 {
			return node, fmt.Errorf("%w: invalid SHA-256 certificate fingerprint", ErrInvalidComputeRouting)
		}
	}
	return node, nil
}

func normalizeComputeTextDefaults(
	defaults *types.ComputeTextDefaults,
	nodes []ComputeNode,
	previous *types.ComputeTextDefaults,
	strict bool,
) (*types.ComputeTextDefaults, error) {
	if defaults == nil {
		return nil, nil
	}
	out := &types.ComputeTextDefaults{}
	var err error
	out.Summary, err = normalizeComputeTextDefaultRoute(
		types.ComputeTextPurposeSummary, defaults.Summary, previous.Route(types.ComputeTextPurposeSummary), nodes, strict,
	)
	if err != nil {
		return nil, err
	}
	out.Question, err = normalizeComputeTextDefaultRoute(
		types.ComputeTextPurposeQuestion, defaults.Question, previous.Route(types.ComputeTextPurposeQuestion), nodes, strict,
	)
	if err != nil {
		return nil, err
	}
	if out.Summary == nil && out.Question == nil {
		return nil, nil
	}
	return out, nil
}

func normalizeComputeTextDefaultRoute(
	purpose string,
	route *types.ComputeTextRouteConfig,
	previous *types.ComputeTextRouteConfig,
	nodes []ComputeNode,
	strict bool,
) (*types.ComputeTextRouteConfig, error) {
	if route == nil {
		return nil, nil
	}
	mode := route.EffectiveMode()
	if mode == types.ComputeTextRouteInherit && !route.HasTargets() {
		return nil, nil
	}
	if mode == types.ComputeTextRouteInherit || mode == types.ComputeTextRouteLocal {
		if strict {
			return nil, fmt.Errorf("%w: %s default route must select a remote node", ErrInvalidComputeRouting, purpose)
		}
		return nil, nil
	}
	if len(route.Targets) == 0 {
		if strict {
			return nil, fmt.Errorf("%w: %s default route requires at least one target", ErrInvalidComputeRouting, purpose)
		}
		return nil, nil
	}
	if len(route.Targets) > types.MaxComputeTextTargets {
		return nil, fmt.Errorf("%w: %s default route has too many targets", ErrInvalidComputeRouting, purpose)
	}

	previousTargets := make(map[string]types.ComputeTextTarget)
	if previous != nil {
		for _, target := range previous.Targets {
			origin := NormalizeComputeOrigin(target.NodeOrigin)
			if origin != "" {
				previousTargets[origin+"|"+strings.TrimSpace(target.ModelID)] = target
			}
		}
	}

	normalized := &types.ComputeTextRouteConfig{
		Mode:            types.ComputeTextRouteCustom,
		Targets:         make([]types.ComputeTextTarget, 0, len(route.Targets)),
		FallbackToLocal: route.FallbackToLocal,
	}
	seen := make(map[string]bool, len(route.Targets))
	for _, raw := range route.Targets {
		origin := NormalizeComputeOrigin(raw.NodeOrigin)
		modelID := strings.TrimSpace(raw.ModelID)
		if origin == "" || origin == ComputeNodeLocal || modelID == "" {
			if strict {
				return nil, fmt.Errorf("%w: %s default route targets must use a remote node and model", ErrInvalidComputeRouting, purpose)
			}
			continue
		}
		key := origin + "|" + modelID
		if seen[key] {
			continue
		}
		seen[key] = true

		node, found := findComputeNode(nodes, origin)
		if !found {
			if strict {
				return nil, fmt.Errorf("%w: %s default route node %s is not paired", ErrInvalidComputeRouting, purpose, origin)
			}
		}
		modelName := strings.TrimSpace(raw.ModelName)
		if found {
			if info, ok := findComputeTextModel(node.TextModels, modelID); ok {
				if info.DisplayName != "" {
					modelName = info.DisplayName
				} else if info.Name != "" {
					modelName = info.Name
				}
			} else if prev, ok := previousTargets[key]; ok {
				if modelName == "" {
					modelName = prev.ModelName
				}
			} else if strict {
				return nil, fmt.Errorf(
					"%w: %s default route model %s on %s is not authorized or not yet discovered",
					ErrInvalidComputeRouting, purpose, modelID, origin,
				)
			}
		}
		normalized.Targets = append(normalized.Targets, types.ComputeTextTarget{
			NodeOrigin: origin,
			ModelID:    modelID,
			ModelName:  modelName,
		})
	}
	if len(normalized.Targets) == 0 {
		return nil, nil
	}
	return normalized, nil
}

func findComputeNode(nodes []ComputeNode, origin string) (ComputeNode, bool) {
	for _, node := range nodes {
		if node.Origin == origin {
			return node, true
		}
	}
	return ComputeNode{}, false
}

func findComputeTextModel(models []ComputeTextModelInfo, modelID string) (ComputeTextModelInfo, bool) {
	for _, model := range models {
		if model.ID == modelID {
			return model, true
		}
	}
	return ComputeTextModelInfo{}, false
}

func (r *ComputeRouter) Probe(ctx context.Context, node ComputeNode) (ComputeNodeInfo, error) {
	node = r.hydrateStoredNodeAuth(node)
	node, err := normalizeComputeNode(node, nil)
	if err != nil {
		return ComputeNodeInfo{}, err
	}
	if node.Origin == ComputeNodeLocal {
		return ComputeNodeInfo{}, fmt.Errorf("%w: enter a remote origin", ErrInvalidComputeRouting)
	}
	reader, err := newComputeReader(node)
	if err != nil {
		return ComputeNodeInfo{}, err
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(ctx, ComputeProbeTimeout)
	defer cancel()
	var headers metadata.MD
	info, err := reader.client.GetInfo(ctx, &proto.GetInfoRequest{}, grpc.Header(&headers))
	if err != nil {
		return ComputeNodeInfo{}, err
	}
	engines, err := reader.ListEngines(ctx, nil)
	if err != nil {
		return ComputeNodeInfo{}, err
	}
	capabilities := computeCapabilities(headers)
	var textModels []ComputeTextModelInfo
	if slices.Contains(capabilities, computeCapabilityTextInference) {
		listed, listErr := proto.NewDocumentComputeClient(reader.conn).ListTextModels(ctx, &proto.ListTextModelsRequest{})
		if listErr != nil {
			return ComputeNodeInfo{}, listErr
		}
		textModels = make([]ComputeTextModelInfo, 0, len(listed.GetModels()))
		for _, m := range listed.GetModels() {
			if m == nil || strings.TrimSpace(m.GetId()) == "" {
				continue
			}
			textModels = append(textModels, ComputeTextModelInfo{
				ID:            strings.TrimSpace(m.GetId()),
				Name:          strings.TrimSpace(m.GetName()),
				DisplayName:   strings.TrimSpace(m.GetDisplayName()),
				ContextWindow: int(m.GetContextWindow()),
			})
		}
	}
	r.updateNodeTextModels(node.Origin, textModels)
	return ComputeNodeInfo{
		Component: "docreader", Origin: node.Origin, Version: info.GetVersion(), Engines: engines,
		Capabilities: capabilities, TextModels: textModels,
	}, nil
}

// hydrateStoredNodeAuth lets a probe identify a saved node by origin while
// keeping its credential and certificate pin server-side.
func (r *ComputeRouter) hydrateStoredNodeAuth(node ComputeNode) ComputeNode {
	node.Weight = 1
	origin := NormalizeComputeOrigin(node.Origin)
	for _, existing := range r.snapshot().Nodes {
		if existing.Origin != origin {
			continue
		}
		if node.Token == "" {
			node.Token = existing.Token
		}
		if node.Fingerprint == "" {
			node.Fingerprint = existing.Fingerprint
		}
		break
	}
	return node
}

func (r *ComputeRouter) updateNodeTextModels(origin string, models []ComputeTextModelInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.config.Nodes {
		if r.config.Nodes[i].Origin != origin {
			continue
		}
		copied := make([]ComputeTextModelInfo, len(models))
		copy(copied, models)
		r.config.Nodes[i].TextModels = copied
		if r.path != "" {
			_ = writeComputeConfig(r.path, r.config)
		}
		return
	}
}

// ListDiscoveredTextModels returns paired remote nodes that have authorized
// text-inference models discovered through pairing or node checks.
func (r *ComputeRouter) ListDiscoveredTextModels() []ComputeTextNodeModels {
	cfg := r.snapshot()
	out := make([]ComputeTextNodeModels, 0, len(cfg.Nodes))
	for _, node := range cfg.Nodes {
		if node.Origin == ComputeNodeLocal || len(node.TextModels) == 0 {
			continue
		}
		models := make([]ComputeTextModelInfo, len(node.TextModels))
		copy(models, node.TextModels)
		out = append(out, ComputeTextNodeModels{
			Origin: node.Origin,
			Models: models,
		})
	}
	return out
}

// LookupTextModel checks whether origin is a paired node with modelID in its
// discovered text-inference catalog.
func (r *ComputeRouter) LookupTextModel(origin, modelID string) (ComputeTextModelInfo, bool) {
	origin = NormalizeComputeOrigin(origin)
	modelID = strings.TrimSpace(modelID)
	if origin == "" || origin == ComputeNodeLocal || modelID == "" {
		return ComputeTextModelInfo{}, false
	}
	cfg := r.snapshot()
	for _, node := range cfg.Nodes {
		if node.Origin != origin {
			continue
		}
		for _, m := range node.TextModels {
			if m.ID == modelID {
				return m, true
			}
		}
	}
	return ComputeTextModelInfo{}, false
}

// NormalizeComputeOrigin canonicalizes a remote HTTPS origin to the same form
// persisted in ComputeRoutingConfig, or returns "local" for the local node.
func NormalizeComputeOrigin(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.EqualFold(trimmed, ComputeNodeLocal) {
		return ComputeNodeLocal
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.ForceQuery || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "" {
		return ""
	}
	port := parsed.Port()
	if port == "" {
		port = "443"
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return ""
	}
	return "https://" + net.JoinHostPort(host, strconv.Itoa(number))
}

// GenerateText executes one text-inference request on a paired compute node.
func (r *ComputeRouter) GenerateText(
	ctx context.Context,
	origin string,
	req *proto.TextInferenceRequest,
) (*proto.TextInferenceResponse, error) {
	normalized := NormalizeComputeOrigin(origin)
	if normalized == "" || normalized == ComputeNodeLocal {
		return nil, fmt.Errorf("%w: invalid remote compute node origin", ErrInvalidComputeRouting)
	}
	cfg := r.snapshot()
	var target *ComputeNode
	for i := range cfg.Nodes {
		if cfg.Nodes[i].Origin == normalized {
			n := cfg.Nodes[i]
			target = &n
			break
		}
	}
	if target == nil {
		return nil, status.Errorf(codes.NotFound, "compute node %s is not paired", normalized)
	}
	reader, err := newComputeReader(*target)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	var trailers metadata.MD
	resp, err := proto.NewDocumentComputeClient(reader.conn).GenerateText(ctx, req, grpc.Trailer(&trailers))
	if err != nil {
		if busy, ok := busyErrorFromTrailers(err, trailers); ok {
			return nil, busy
		}
		return nil, err
	}
	return resp, nil
}

func computeCapabilities(headers metadata.MD) []string {
	var capabilities []string
	for _, capability := range headers.Get(computeCapabilityHeader) {
		switch capability {
		case computeCapabilityDocumentProcessing, computeCapabilityTextInference:
			if !slices.Contains(capabilities, capability) {
				capabilities = append(capabilities, capability)
			}
		}
	}
	return capabilities
}

func newComputeReader(node ComputeNode) (*GRPCDocumentReader, error) {
	pin, _ := hex.DecodeString(node.Fingerprint) // validated before persistence
	reader := &GRPCDocumentReader{}
	err := reader.connectWithAuth(strings.TrimPrefix(node.Origin, "https://"), &docclient.AuthConfig{
		TLSEnabled: true, AuthToken: node.Token, CertificatePin: pin,
	}, grpc.WithDisableRetry(), grpc.WithNoProxy())
	if err != nil {
		return nil, err
	}
	return reader, nil
}

type computeCandidate struct {
	node     ComputeNode
	position int
	reader   interfaces.DocumentReader
	remote   *GRPCDocumentReader
	managed  *managedComputeReader
}

type managedComputeReader struct {
	mu     sync.Mutex
	reader *GRPCDocumentReader
	closed bool
}

func (m *managedComputeReader) current() *GRPCDocumentReader {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.reader
}

func (m *managedComputeReader) replace(next *GRPCDocumentReader) bool {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		if next != nil {
			_ = next.Close()
		}
		return false
	}
	old := m.reader
	m.reader = next
	m.mu.Unlock()
	if old != nil && old != next {
		_ = old.Close()
	}
	return true
}

func (m *managedComputeReader) close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	old := m.reader
	m.reader = nil
	m.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
}

func isRetryableProbeError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	switch status.Code(err) {
	case codes.DeadlineExceeded, codes.Unavailable:
		return true
	default:
		return false
	}
}

func probeCandidate(
	ctx context.Context,
	probeCtx context.Context,
	candidate computeCandidate,
	useDocumentCompute bool,
	engineName string,
	fileType string,
) (computeCandidate, bool) {
	maxAttempts := 1
	if candidate.node.Origin != ComputeNodeLocal {
		maxAttempts = computeProbeMaxAttempts
		if maxAttempts < 1 {
			maxAttempts = 1
		}
	}

	timeout := computeProbeTimeout
	if timeout <= 0 {
		timeout = ComputeProbeTimeout
	}

	var lastPhase string
	var lastErr error
	var lastElapsed time.Duration

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if probeCtx.Err() != nil {
			return candidate, false
		}
		attemptStart := time.Now()
		attemptCtx, cancelAttempt := context.WithTimeout(probeCtx, timeout)

		reader := candidate.reader
		remote := candidate.remote
		if candidate.node.Origin != ComputeNodeLocal && (attempt > 1 || remote == nil) {
			lastPhase = "dial"
			fresh, err := newComputeReader(candidate.node)
			if err != nil {
				cancelAttempt()
				lastErr = err
				lastElapsed = time.Since(attemptStart)
				logger.Warnf(ctx,
					"DocReader node %s probe failed (phase=%s attempt=%d/%d elapsed=%s): %v",
					candidate.node.Origin, lastPhase, attempt, maxAttempts, lastElapsed.Round(time.Millisecond), err,
				)
				if attempt < maxAttempts && probeCtx.Err() == nil && isRetryableProbeError(err) {
					if !sleepWithContext(probeCtx, computeProbeRetryDelay) {
						return candidate, false
					}
					continue
				}
				break
			}
			if !candidate.managed.replace(fresh) {
				cancelAttempt()
				return candidate, false
			}
			reader, remote = fresh, fresh
			candidate.reader, candidate.remote = reader, remote
		}

		var capabilities []string
		if remote != nil {
			lastPhase = "GetInfo"
			var headers metadata.MD
			_, err := remote.client.GetInfo(attemptCtx, &proto.GetInfoRequest{}, grpc.Header(&headers))
			if err != nil && (useDocumentCompute || status.Code(err) != codes.Unimplemented) {
				cancelAttempt()
				lastErr = err
				lastElapsed = time.Since(attemptStart)
				if probeCtx.Err() == nil {
					logger.Warnf(ctx,
						"DocReader node %s probe failed (phase=%s attempt=%d/%d elapsed=%s): %v",
						candidate.node.Origin, lastPhase, attempt, maxAttempts, lastElapsed.Round(time.Millisecond), err,
					)
				}
				if attempt < maxAttempts && probeCtx.Err() == nil && isRetryableProbeError(err) {
					if !sleepWithContext(probeCtx, computeProbeRetryDelay) {
						return candidate, false
					}
					continue
				}
				break
			}
			if err == nil {
				capabilities = computeCapabilities(headers)
			}
		}

		lastPhase = "ListEngines"
		engines, err := reader.ListEngines(attemptCtx, nil)
		cancelAttempt()
		lastElapsed = time.Since(attemptStart)
		if err != nil {
			lastErr = err
			if probeCtx.Err() == nil {
				logger.Warnf(ctx,
					"DocReader node %s probe failed (phase=%s attempt=%d/%d elapsed=%s): %v",
					candidate.node.Origin, lastPhase, attempt, maxAttempts, lastElapsed.Round(time.Millisecond), err,
				)
			}
			if attempt < maxAttempts && probeCtx.Err() == nil && isRetryableProbeError(err) {
				if !sleepWithContext(probeCtx, computeProbeRetryDelay) {
					return candidate, false
				}
				continue
			}
			break
		}

		supported := engineIsSupported(engines, engineName, fileType)
		if supported && useDocumentCompute && remote != nil {
			supported = slices.Contains(capabilities, computeCapabilityDocumentProcessing) &&
				engineIsSupported(engines, BuiltinEngineName, fileType)
		}
		if supported {
			if attempt > 1 {
				logger.Infof(ctx,
					"DocReader node %s probe succeeded on retry (attempt=%d/%d elapsed=%s)",
					candidate.node.Origin, attempt, maxAttempts, lastElapsed.Round(time.Millisecond),
				)
			}
			return candidate, true
		}
		lastErr = nil
		break
	}

	if probeCtx.Err() != context.Canceled {
		logger.Warnf(ctx,
			"DocReader node %s was skipped: supported=false phase=%s elapsed=%s probe_error=%v",
			candidate.node.Origin, lastPhase, lastElapsed.Round(time.Millisecond), lastErr,
		)
	}
	return candidate, false
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (r *ComputeRouter) Read(ctx context.Context, req *types.ReadRequest) (*types.ReadResult, error) {
	cfg, rotation := r.snapshotWithRotation()
	if !cfg.Enabled || req.URL != "" {
		return r.DocumentReader.Read(ctx, req)
	}
	useDocumentCompute := req.DocumentCompute != nil && slices.ContainsFunc(cfg.Nodes, func(node ComputeNode) bool {
		return node.IsEnabled() && node.DocumentProcessing
	})
	candidates := make([]computeCandidate, 0, len(cfg.Nodes))
	for position, node := range cfg.Nodes {
		if !node.IsEnabled() {
			continue
		}
		if useDocumentCompute && node.Origin != ComputeNodeLocal && !node.DocumentProcessing {
			continue
		}
		candidate := computeCandidate{node: node, position: position, reader: r.DocumentReader}
		if node.Origin != ComputeNodeLocal {
			managed := &managedComputeReader{}
			defer managed.close()
			candidate.managed = managed
			reader, err := newComputeReader(node)
			if err != nil {
				logger.Warnf(ctx, "DocReader node %s was skipped: %v", node.Origin, err)
				continue
			}
			managed.replace(reader)
			candidate.reader, candidate.remote = reader, reader
		}
		candidates = append(candidates, candidate)
	}

	// Probe candidates before sending document bytes. A failed readiness RPC
	// can safely retry once or disqualify a node; the Read RPC itself is never
	// replayed here.
	probeCtx, cancelProbes := context.WithCancel(ctx)
	engineName := req.ParserEngine
	fileType := strings.TrimPrefix(strings.ToLower(req.FileType), ".")
	type probeOutcome struct {
		candidate computeCandidate
		supported bool
	}
	readiness := make([]chan probeOutcome, len(candidates))
	for index, candidate := range candidates {
		ready := make(chan probeOutcome, 1)
		readiness[index] = ready
		go func(c computeCandidate) {
			resolved, supported := probeCandidate(ctx, probeCtx, c, useDocumentCompute, engineName, fileType)
			ready <- probeOutcome{candidate: resolved, supported: supported}
		}(candidate)
	}
	eligible := make([]computeCandidate, 0, len(candidates))
	for i := range candidates {
		outcome := <-readiness[i]
		if outcome.supported {
			eligible = append(eligible, outcome.candidate)
			if cfg.Strategy == localComputeStrategy {
				break
			}
		}
	}
	cancelProbes()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(eligible) == 0 {
		if useDocumentCompute {
			return nil, status.Error(codes.Unavailable, "no configured node is ready for PDF document processing")
		}
		return nil, status.Error(codes.Unavailable, "no configured DocReader node is available for this parser and file type")
	}
	var chosen computeCandidate
	if cfg.Strategy == rotateComputeStrategy {
		chosen = rotation.choose(eligible, useDocumentCompute)
	} else {
		chosen = r.chooseForCapability(cfg, eligible, useDocumentCompute)
	}
	logger.Infof(ctx, "DocReader node %s selected (strategy=%s request=%s)", chosen.node.Origin, cfg.Strategy, req.RequestID)
	var result *types.ReadResult
	var err error
	if useDocumentCompute && chosen.remote != nil {
		result, err = chosen.remote.computeDocument(ctx, req)
	} else {
		result, err = chosen.reader.Read(ctx, req)
	}
	if err != nil {
		return nil, fmt.Errorf("DocReader node %s: %w", chosen.node.Origin, err)
	}
	if result != nil {
		result.DocumentComputed = useDocumentCompute
		if result.Metadata == nil {
			result.Metadata = make(map[string]string)
		}
		result.Metadata["docreader_node"] = chosen.node.Origin
		result.Metadata["docreader_strategy"] = cfg.Strategy
		if chosen.remote != nil {
			result.ImageDirPath = ""
		}
	}
	return result, nil
}

func engineIsSupported(engines []types.ParserEngineInfo, engineName, fileType string) bool {
	for _, engine := range engines {
		if !engine.Available || (engineName != "" && engineName != "auto" && engineName != engine.Name) {
			continue
		}
		for _, supported := range engine.FileTypes {
			if strings.EqualFold(strings.TrimPrefix(supported, "."), fileType) {
				return true
			}
		}
	}
	return false
}

func (r *ComputeRouter) choose(cfg ComputeRoutingConfig, eligible []computeCandidate) computeCandidate {
	return r.chooseForCapability(cfg, eligible, false)
}

func (r *computeRotation) choose(eligible []computeCandidate, documentProcessing bool) computeCandidate {
	r.mu.Lock()
	defer r.mu.Unlock()
	nextPosition := &r.nextParsePosition
	if documentProcessing {
		nextPosition = &r.nextDocumentPosition
	}
	// Positions refer to the configured list so a skipped node keeps its place.
	chosen := eligible[0]
	for _, candidate := range eligible {
		if candidate.position >= *nextPosition {
			chosen = candidate
			break
		}
	}
	*nextPosition = chosen.position + 1
	return chosen
}

func (r *ComputeRouter) chooseForCapability(cfg ComputeRoutingConfig, eligible []computeCandidate, documentProcessing bool) computeCandidate {
	if cfg.Strategy != weightedComputeStrategy {
		return eligible[0]
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	scores := r.scores
	if documentProcessing {
		scores = r.documentScores
	}
	if cfg.Revision != r.config.Revision {
		// An in-flight request retains its routing snapshot. Do not mutate
		// the new configuration's weighted round-robin state.
		scores = make(map[string]int)
	}
	active := make(map[string]bool, len(eligible))
	total := 0
	best := eligible[0]
	for _, candidate := range eligible {
		node := candidate.node
		active[node.Origin] = true
		scores[node.Origin] += node.Weight
		total += node.Weight
		if scores[node.Origin] > scores[best.node.Origin] {
			best = candidate
		}
	}
	for node := range scores {
		if !active[node] {
			delete(scores, node)
		}
	}
	scores[best.node.Origin] -= total
	return best
}
