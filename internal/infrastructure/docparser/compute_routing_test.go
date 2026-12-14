package docparser

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/docreader/proto"
	"github.com/Tencent/WeKnora/internal/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestComputeRoutingWeightedAndOrdered(t *testing.T) {
	r, err := NewComputeRouter(nil, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	nodes := []computeCandidate{
		{node: ComputeNode{Origin: "a", Weight: 3}},
		{node: ComputeNode{Origin: "b", Weight: 1}},
	}
	cfg := ComputeRoutingConfig{Strategy: weightedComputeStrategy}
	counts := map[string]int{}
	for range 40 {
		counts[r.choose(cfg, nodes).node.Origin]++
	}
	if counts["a"] != 30 || counts["b"] != 10 {
		t.Fatalf("weight 3:1 yielded %v", counts)
	}
	if got := r.choose(cfg, nodes[1:]).node.Origin; got != "b" {
		t.Fatalf("unavailable first node: chose %s", got)
	}
	nodes[0].node.Weight = 1
	clear(r.scores)
	for _, expected := range []string{"a", "b", "a", "b"} {
		if got := r.choose(cfg, nodes).node.Origin; got != expected {
			t.Fatalf("weight 1:1: expected %s, got %s", expected, got)
		}
	}
	cfg.Strategy = localComputeStrategy
	if got := r.choose(cfg, nodes).node.Origin; got != "a" {
		t.Fatalf("ordered route chose %s", got)
	}
}

func TestComputeRotationSkipsUnavailableNodesAndKeepsTheirPosition(t *testing.T) {
	rotation := &computeRotation{}
	nodes := []computeCandidate{
		{node: ComputeNode{Origin: "a", Weight: 80}, position: 0},
		{node: ComputeNode{Origin: ComputeNodeLocal, Weight: 10}, position: 1},
		{node: ComputeNode{Origin: "c", Weight: 1}, position: 2},
	}
	for _, step := range []struct {
		want       string
		eligible   []computeCandidate
		processing bool
	}{
		{"a", nodes, false},
		{"c", []computeCandidate{nodes[0], nodes[2]}, false},
		{"a", nodes, true},
		{"a", nodes, false},
		{ComputeNodeLocal, nodes, false},
		{ComputeNodeLocal, nodes, true},
		{"c", nodes, false},
		{"a", nodes, false},
	} {
		if got := rotation.choose(step.eligible, step.processing).node.Origin; got != step.want {
			t.Fatalf("processing=%t: selected %q, want %q", step.processing, got, step.want)
		}
	}
}

func TestComputeRotationConcurrentSelections(t *testing.T) {
	rotation := &computeRotation{}
	nodes := []computeCandidate{
		{node: ComputeNode{Origin: "a"}, position: 0},
		{node: ComputeNode{Origin: "b"}, position: 1},
		{node: ComputeNode{Origin: "c"}, position: 2},
	}
	const requests = 60
	results := make(chan string, requests)
	var workers sync.WaitGroup
	for range requests {
		workers.Go(func() { results <- rotation.choose(nodes, false).node.Origin })
	}
	workers.Wait()
	close(results)
	counts := map[string]int{}
	for origin := range results {
		counts[origin]++
	}
	for _, candidate := range nodes {
		if counts[candidate.node.Origin] != requests/len(nodes) {
			t.Fatalf("concurrent round robin produced %v", counts)
		}
	}
}

func TestComputeRotationResetsOnSaveAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routing.json")
	r, err := NewComputeRouter(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ComputeRoutingConfig{Enabled: true, Strategy: rotateComputeStrategy, Nodes: []ComputeNode{
		{Origin: "https://192.0.2.1", Token: "private-node-token", Weight: 9},
		{Origin: ComputeNodeLocal, Weight: 1},
	}}); err != nil {
		t.Fatal(err)
	}
	cfg, oldRotation := r.snapshotWithRotation()
	nodes := []computeCandidate{{node: cfg.Nodes[0], position: 0}, {node: cfg.Nodes[1], position: 1}}
	oldRotation.choose(nodes, false)
	oldRotation.choose(nodes, true)
	if err := r.Save(r.Config()); err != nil {
		t.Fatal(err)
	}
	_, newRotation := r.snapshotWithRotation()
	if got := oldRotation.choose(nodes, false).node.Origin; got != ComputeNodeLocal {
		t.Fatalf("in-flight configuration selected %q, want local", got)
	}
	for _, processing := range []bool{false, true} {
		if got := newRotation.choose(nodes, processing).node.Origin; got != cfg.Nodes[0].Origin {
			t.Fatalf("saved configuration selected %q, want %q", got, cfg.Nodes[0].Origin)
		}
	}
	reloaded, err := NewComputeRouter(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	loaded, reloadedRotation := reloaded.snapshotWithRotation()
	if loaded.Strategy != rotateComputeStrategy || loaded.Nodes[0].Weight != 9 {
		t.Fatalf("stored strategy or weight lost on reload: %s / %d", loaded.Strategy, loaded.Nodes[0].Weight)
	}
	if got := reloadedRotation.choose(nodes, false).node.Origin; got != cfg.Nodes[0].Origin {
		t.Fatalf("reloaded configuration selected %q, want %q", got, cfg.Nodes[0].Origin)
	}
}

func TestComputeRoutingPreservesLocalOrderAndAllowsLocalFirst(t *testing.T) {
	const token = "private-node-token"
	localWeight := 7
	normalized, err := normalizeComputeConfig(ComputeRoutingConfig{
		Enabled:  true,
		Strategy: localComputeStrategy,
		Nodes: []ComputeNode{
			{Origin: ComputeNodeLocal, Enabled: boolPtr(true), Weight: localWeight},
			{Origin: "https://192.0.2.10:443", Enabled: boolPtr(true), Token: token, Weight: 3},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(normalized.Nodes) != 2 {
		t.Fatalf("expected local and remote nodes, got %+v", normalized.Nodes)
	}
	if normalized.Nodes[0].Origin != ComputeNodeLocal ||
		normalized.Nodes[0].Weight != localWeight ||
		normalized.Nodes[1].Origin != "https://192.0.2.10:443" {
		t.Fatalf("explicit local position and weight must be preserved: %+v", normalized.Nodes)
	}
	if !normalized.Enabled {
		t.Fatalf("expected routing enabled when a remote node is enabled")
	}
}

func TestComputeRoutingAddsLocalFallbackWhenMissing(t *testing.T) {
	const token = "private-node-token"
	normalized, err := normalizeComputeConfig(ComputeRoutingConfig{
		Enabled:  true,
		Strategy: localComputeStrategy,
		Nodes: []ComputeNode{
			{Origin: "https://192.0.2.11:443", Token: token, Weight: 1},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(normalized.Nodes) != 2 || normalized.Nodes[1].Origin != ComputeNodeLocal ||
		!normalized.Nodes[1].IsEnabled() || normalized.Nodes[1].Weight != 1 {
		t.Fatalf("expected an appended enabled local fallback, got %+v", normalized.Nodes)
	}
}

func TestComputeRoutingMigratesLegacyDisabledToLocalOnly(t *testing.T) {
	const token = "private-node-token"
	normalized, err := normalizeComputeConfig(ComputeRoutingConfig{
		Enabled:  false,
		Strategy: localComputeStrategy,
		Nodes: []ComputeNode{
			{Origin: "https://192.0.2.12:443", Token: token, Weight: 1},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Enabled {
		t.Fatalf("legacy disabled routing must stay disabled at top level")
	}
	if len(normalized.Nodes) != 2 ||
		normalized.Nodes[0].Origin != "https://192.0.2.12:443" || normalized.Nodes[0].IsEnabled() ||
		normalized.Nodes[1].Origin != ComputeNodeLocal || !normalized.Nodes[1].IsEnabled() {
		t.Fatalf("legacy disabled routing must keep remote disabled and enable local: %+v", normalized.Nodes)
	}
}

func TestComputeRoutingRequiresAtLeastOneEnabledNode(t *testing.T) {
	_, err := normalizeComputeConfig(ComputeRoutingConfig{
		Enabled:  true,
		Strategy: localComputeStrategy,
		Nodes: []ComputeNode{
			{Origin: "https://192.0.2.13:443", Enabled: boolPtr(false), Token: "private-node-token", Weight: 1},
			{Origin: ComputeNodeLocal, Enabled: boolPtr(false), Weight: 1},
		},
	}, nil)
	if !errors.Is(err, ErrInvalidComputeRouting) {
		t.Fatalf("expected invalid routing error when all nodes disabled, got %v", err)
	}
}

func TestComputeRoutingRemoteOnlySkipsDisabledLocalFallback(t *testing.T) {
	origTimeout, origAttempts, origDelay := computeProbeTimeout, computeProbeMaxAttempts, computeProbeRetryDelay
	computeProbeTimeout = 100 * time.Millisecond
	computeProbeMaxAttempts = 1
	computeProbeRetryDelay = 10 * time.Millisecond
	t.Cleanup(func() {
		computeProbeTimeout, computeProbeMaxAttempts, computeProbeRetryDelay = origTimeout, origAttempts, origDelay
	})

	r, err := NewComputeRouter(&localComputeTestReader{}, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	err = r.Save(ComputeRoutingConfig{Enabled: true, Strategy: localComputeStrategy, Nodes: []ComputeNode{
		{Origin: "https://192.0.2.1:1", Enabled: boolPtr(true), Token: "private-node-token", Weight: 1},
		{Origin: ComputeNodeLocal, Enabled: boolPtr(false), Weight: 1},
	}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Read(t.Context(), &types.ReadRequest{FileType: "pdf", ParserEngine: "builtin"})
	if result != nil || status.Code(err) != codes.Unavailable {
		t.Fatalf("expected unavailable error when local fallback is disabled, got result=%v err=%v", result, err)
	}
}

func TestComputeRoutingAllowsMaxRemoteNodesPlusLocalFallback(t *testing.T) {
	nodes := make([]ComputeNode, 0, maxComputeNodes)
	for i := 0; i < maxComputeNodes; i++ {
		nodes = append(nodes, ComputeNode{
			Origin: fmt.Sprintf("https://192.0.2.%d:443", i+20),
			Token:  "private-node-token",
			Weight: 1,
		})
	}
	normalized, err := normalizeComputeConfig(ComputeRoutingConfig{
		Enabled:  true,
		Strategy: localComputeStrategy,
		Nodes:    nodes,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(normalized.Nodes) != maxComputeNodes+1 ||
		normalized.Nodes[len(normalized.Nodes)-1].Origin != ComputeNodeLocal {
		t.Fatalf("expected %d remote nodes plus the local fallback, got %+v", maxComputeNodes, normalized.Nodes)
	}
}

func TestComputeRoutingPersistsAndRedactsNodeCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	r, err := NewComputeRouter(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	const token = "private-node-token"
	initial := ComputeRoutingConfig{Enabled: true, Strategy: localComputeStrategy, Nodes: []ComputeNode{
		{Origin: "https://192.168.1.35:1180/", Token: token, Weight: 1},
	}}
	if err := r.Save(initial); err != nil {
		t.Fatal(err)
	}
	masked := r.Config()
	if masked.Nodes[0].Token != "" || masked.Nodes[0].Origin != "https://192.168.1.35:1180" {
		t.Fatalf("unexpected public configuration")
	}
	masked.Nodes[0].Weight = 3
	if err := r.Save(masked); err != nil {
		t.Fatal(err)
	}
	if err := r.Save(masked); !errors.Is(err, ErrComputeRoutingConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	got, err := NewComputeRouter(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	loaded := got.snapshot().Nodes[0]
	if loaded.Weight != 3 || loaded.Token != token {
		t.Fatalf("saved node settings did not survive reload")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("unexpected permissions %v", info.Mode().Perm())
	}
}

type localComputeTestReader struct{ GRPCDocumentReader }

func (r *localComputeTestReader) Read(context.Context, *types.ReadRequest) (*types.ReadResult, error) {
	return &types.ReadResult{MarkdownContent: "local test document"}, nil
}

func (r *localComputeTestReader) ListEngines(context.Context, map[string]string) ([]types.ParserEngineInfo, error) {
	return []types.ParserEngineInfo{{Name: "builtin", FileTypes: []string{"pdf"}, Available: true}}, nil
}

func TestComputeRoutingSkipsUnavailableNodeBeforeReading(t *testing.T) {
	origTimeout, origAttempts, origDelay := computeProbeTimeout, computeProbeMaxAttempts, computeProbeRetryDelay
	computeProbeTimeout = 150 * time.Millisecond
	computeProbeMaxAttempts = 2
	computeProbeRetryDelay = 10 * time.Millisecond
	t.Cleanup(func() {
		computeProbeTimeout, computeProbeMaxAttempts, computeProbeRetryDelay = origTimeout, origAttempts, origDelay
	})

	r, err := NewComputeRouter(&localComputeTestReader{}, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	err = r.Save(ComputeRoutingConfig{Enabled: true, Strategy: localComputeStrategy, Nodes: []ComputeNode{
		{Origin: "https://192.0.2.1:1", Token: "private-node-token", Weight: 1},
		{Origin: ComputeNodeLocal, Weight: 1},
	}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Read(t.Context(), &types.ReadRequest{FileType: "pdf", ParserEngine: "builtin"})
	if err != nil || result.Metadata["docreader_node"] != ComputeNodeLocal {
		t.Fatalf("expected local fallback, got %v, %v", result, err)
	}
}

type computeTestServer struct {
	proto.UnimplementedDocReaderServer
}

func (s computeTestServer) GetInfo(ctx context.Context, _ *proto.GetInfoRequest) (*proto.GetInfoResponse, error) {
	if got := metadata.ValueFromIncomingContext(ctx, "authorization"); len(got) != 1 || got[0] != "Bearer compute-test-secret" {
		return nil, status.Error(codes.Unauthenticated, "invalid credential")
	}
	return &proto.GetInfoResponse{Version: "fixture"}, nil
}

func (s computeTestServer) ListEngines(ctx context.Context, _ *proto.ListEnginesRequest) (*proto.ListEnginesResponse, error) {
	if got := metadata.ValueFromIncomingContext(ctx, "authorization"); len(got) != 1 || got[0] != "Bearer compute-test-secret" {
		return nil, status.Error(codes.Unauthenticated, "invalid credential")
	}
	return &proto.ListEnginesResponse{Engines: []*proto.ParserEngineInfo{
		{Name: "builtin", FileTypes: []string{"pdf"}, Available: true},
	}}, nil
}

func (s computeTestServer) ReadStream(req *proto.ReadRequest, stream proto.DocReader_ReadStreamServer) error {
	if string(req.GetFileContent()) == "fail-after-send" {
		return status.Error(codes.Unavailable, "remote outcome unknown")
	}
	if err := stream.Send(&proto.ReadStreamResponse{Payload: &proto.ReadStreamResponse_Meta{Meta: &proto.ReadStreamMeta{
		MarkdownContent: "remote document", ImageCount: 1,
	}}}); err != nil {
		return err
	}
	return stream.Send(&proto.ReadStreamResponse{Payload: &proto.ReadStreamResponse_Image{Image: &proto.ImageRef{
		Filename: "figure.png", ImageData: []byte{1, 2, 3},
	}}})
}

func TestComputeRoutingPinnedTLSStreamsImagesAndDoesNotReplay(t *testing.T) {
	fixture := httptest.NewTLSServer(nil)
	cert := fixture.TLS.Certificates[0]
	fixture.Close()
	fingerprint := sha256.Sum256(cert.Certificate[0])
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{Certificates: []tls.Certificate{cert}})))
	proto.RegisterDocReaderServer(server, computeTestServer{})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	r, err := NewComputeRouter(&localComputeTestReader{}, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The integration fixture uses a loopback listener, so it fills the
	// in-memory routing configuration directly.
	remote := ComputeNode{Origin: "https://" + listener.Addr().String(), Weight: 1,
		Token: "compute-test-secret", Fingerprint: hex.EncodeToString(fingerprint[:])}
	r.config = ComputeRoutingConfig{Enabled: true, Strategy: localComputeStrategy, Nodes: []ComputeNode{
		remote, {Origin: ComputeNodeLocal, Weight: 1},
	}}
	req := &types.ReadRequest{FileType: "pdf", ParserEngine: "builtin", FileContent: []byte("fixture")}
	result, err := r.Read(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if result.MarkdownContent != "remote document" || result.Metadata["docreader_node"] != remote.Origin ||
		len(result.ImageRefs) != 1 || string(result.ImageRefs[0].ImageData) != "\x01\x02\x03" {
		t.Fatal("expected remote text, node metadata and streamed image")
	}
	req.FileContent = []byte("fail-after-send")
	if result, err = r.Read(t.Context(), req); result != nil || status.Code(err) != codes.Unavailable {
		t.Fatalf("read must fail without invoking the local backup, got result=%v error=%v", result, err)
	}

	r.config.Strategy = rotateComputeStrategy
	req.FileContent = []byte("fixture")
	for _, origin := range []string{remote.Origin, ComputeNodeLocal} {
		result, err := r.Read(t.Context(), req)
		if err != nil || result.Metadata["docreader_node"] != origin || result.Metadata["docreader_strategy"] != "rotate" {
			t.Fatalf("round robin expected %s and rotate metadata, got result=%v error=%v", origin, result, err)
		}
	}
	req.FileContent = []byte("fail-after-send")
	if result, err = r.Read(t.Context(), req); result != nil || status.Code(err) != codes.Unavailable {
		t.Fatalf("round robin must not replay a read after submission, got result=%v error=%v", result, err)
	}
}

func TestComputeRouterProbeReusesStoredNodeAuth(t *testing.T) {
	r, err := NewComputeRouter(nil, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	const token = "private-node-token"
	fingerprint := fmt.Sprintf("%064x", 1)
	r.config = ComputeRoutingConfig{Enabled: true, Strategy: localComputeStrategy, Nodes: []ComputeNode{
		{Origin: "https://192.0.2.10:443", Token: token, Fingerprint: fingerprint, Weight: 2},
	}}
	hydrated := r.hydrateStoredNodeAuth(ComputeNode{Origin: "https://192.0.2.10:443/", Weight: 1})
	if hydrated.Token != token || hydrated.Fingerprint != fingerprint || hydrated.Weight != 1 {
		t.Fatalf("expected stored auth by origin, got %+v", hydrated)
	}
	other := r.hydrateStoredNodeAuth(ComputeNode{Origin: "https://192.0.2.11:443", Weight: 1})
	if other.Token != "" || other.Fingerprint != "" {
		t.Fatalf("credentials leaked to another origin: %+v", other)
	}
}

type flakyProbeComputeTestServer struct {
	computeTestServer
	listCalls atomic.Int32
	firstWait time.Duration
}

func (s *flakyProbeComputeTestServer) ListEngines(ctx context.Context, req *proto.ListEnginesRequest) (*proto.ListEnginesResponse, error) {
	if s.listCalls.Add(1) == 1 {
		select {
		case <-time.After(s.firstWait):
		case <-ctx.Done():
			return nil, status.FromContextError(ctx.Err()).Err()
		}
	}
	return s.computeTestServer.ListEngines(ctx, req)
}

func TestComputeRoutingRetriesTimedOutRemoteProbeBeforeFallback(t *testing.T) {
	origTimeout, origAttempts, origDelay := computeProbeTimeout, computeProbeMaxAttempts, computeProbeRetryDelay
	computeProbeTimeout = 150 * time.Millisecond
	computeProbeMaxAttempts = 2
	computeProbeRetryDelay = 10 * time.Millisecond
	t.Cleanup(func() {
		computeProbeTimeout, computeProbeMaxAttempts, computeProbeRetryDelay = origTimeout, origAttempts, origDelay
	})

	fixture := httptest.NewTLSServer(nil)
	cert := fixture.TLS.Certificates[0]
	fixture.Close()
	fingerprint := sha256.Sum256(cert.Certificate[0])
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	flaky := &flakyProbeComputeTestServer{firstWait: 500 * time.Millisecond}
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{Certificates: []tls.Certificate{cert}})))
	proto.RegisterDocReaderServer(server, flaky)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	r, err := NewComputeRouter(&localComputeTestReader{}, filepath.Join(t.TempDir(), "routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	remote := ComputeNode{
		Origin:      "https://" + listener.Addr().String(),
		Weight:      2,
		Token:       "compute-test-secret",
		Fingerprint: hex.EncodeToString(fingerprint[:]),
	}
	r.config = ComputeRoutingConfig{
		Enabled:  true,
		Strategy: localComputeStrategy,
		Nodes:    []ComputeNode{remote, {Origin: ComputeNodeLocal, Weight: 1}},
	}
	result, err := r.Read(t.Context(), &types.ReadRequest{
		FileType:     "pdf",
		ParserEngine: "builtin",
		FileContent:  []byte("fixture"),
	})
	if err != nil {
		t.Fatalf("expected remote node after probe retry, got error: %v", err)
	}
	if result.Metadata["docreader_node"] != remote.Origin || result.MarkdownContent != "remote document" {
		t.Fatalf("expected remote node %s after probe retry, got node=%s content=%q",
			remote.Origin, result.Metadata["docreader_node"], result.MarkdownContent)
	}
	if got := flaky.listCalls.Load(); got != 2 {
		t.Fatalf("expected 2 ListEngines probe attempts, got %d", got)
	}
}

func TestComputeRoutingSaveClearsTextDefaultsWhenRemovingLastRemoteNode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routing.json")
	r, err := NewComputeRouter(&localComputeTestReader{}, path)
	if err != nil {
		t.Fatal(err)
	}

	remoteA := "https://192.0.2.35:1180"
	remoteB := "https://192.0.2.36:1180"
	textModel := ComputeTextModelInfo{ID: "hybrag-ollama-qwen35-2b-qa", Name: "qwen3.5:2b", DisplayName: "V-Scheduler Ollama QA"}
	defaultRoute := &types.ComputeTextRouteConfig{
		Mode: types.ComputeTextRouteCustom,
		Targets: []types.ComputeTextTarget{
			{NodeOrigin: remoteA, ModelID: textModel.ID, ModelName: textModel.DisplayName},
		},
	}

	if err := r.Save(ComputeRoutingConfig{
		Enabled:  true,
		Strategy: localComputeStrategy,
		Nodes: []ComputeNode{
			{Origin: remoteA, Token: "remote-a-secret-token", Weight: 2, TextModels: []ComputeTextModelInfo{textModel}},
			{Origin: remoteB, Token: "remote-b-secret-token", Weight: 1, TextModels: []ComputeTextModelInfo{textModel}},
			{Origin: ComputeNodeLocal, Weight: 1},
		},
		TextDefaults: &types.ComputeTextDefaults{
			Summary:  defaultRoute.Clone(),
			Question: defaultRoute.Clone(),
		},
	}); err != nil {
		t.Fatalf("initial save failed: %v", err)
	}

	// Legacy client omitting TextDefaults while keeping remote nodes preserves previous defaults.
	cfg := r.Config()
	cfg.TextDefaults = nil
	if err := r.Save(cfg); err != nil {
		t.Fatalf("save with nil TextDefaults failed: %v", err)
	}
	if r.TextDefault(types.ComputeTextPurposeSummary) == nil || r.TextDefault(types.ComputeTextPurposeQuestion) == nil {
		t.Fatalf("expected previous text defaults to be preserved when nil is omitted")
	}

	// Removing one remote node while explicitly clearing TextDefaults succeeds.
	cfg = r.Config()
	cfg.Nodes = []ComputeNode{
		{Origin: remoteB, Weight: 1},
		{Origin: ComputeNodeLocal, Weight: 1},
	}
	cfg.TextDefaults = &types.ComputeTextDefaults{}
	if err := r.Save(cfg); err != nil {
		t.Fatalf("save removing one node with empty TextDefaults failed: %v", err)
	}
	if r.TextDefaults() != nil {
		t.Fatalf("expected TextDefaults to be cleared, got %+v", r.TextDefaults())
	}

	// Re-configure TextDefaults pointing to remoteB, then remove the last remote node.
	cfg = r.Config()
	cfg.TextDefaults = &types.ComputeTextDefaults{
		Summary: &types.ComputeTextRouteConfig{
			Mode: types.ComputeTextRouteCustom,
			Targets: []types.ComputeTextTarget{
				{NodeOrigin: remoteB, ModelID: textModel.ID, ModelName: textModel.DisplayName},
			},
		},
		Question: &types.ComputeTextRouteConfig{
			Mode: types.ComputeTextRouteCustom,
			Targets: []types.ComputeTextTarget{
				{NodeOrigin: remoteB, ModelID: textModel.ID, ModelName: textModel.DisplayName},
			},
		},
	}
	if err := r.Save(cfg); err != nil {
		t.Fatalf("save setting remoteB TextDefaults failed: %v", err)
	}

	// Removing the last remote node with empty TextDefaults (as sent by the UI) must succeed
	// and clear TextDefaults instead of restoring stale previousTextDefaults.
	cfg = r.Config()
	cfg.Enabled = false
	cfg.Nodes = []ComputeNode{}
	cfg.TextDefaults = &types.ComputeTextDefaults{}
	if err := r.Save(cfg); err != nil {
		t.Fatalf("save removing last remote node failed: %v", err)
	}
	if r.TextDefaults() != nil {
		t.Fatalf("expected TextDefaults to be nil after removing last remote node, got %+v", r.TextDefaults())
	}
	if len(r.Config().Nodes) != 0 {
		t.Fatalf("expected no nodes after removing last remote node, got %+v", r.Config().Nodes)
	}
}
