package service

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/WeKnora/internal/infrastructure/chunker"
	"github.com/Tencent/WeKnora/internal/infrastructure/docparser"
	"github.com/Tencent/WeKnora/internal/models/asr"
	"github.com/Tencent/WeKnora/internal/sourceloc"
	"github.com/Tencent/WeKnora/internal/types"
)

func TestAttachStructureBlocksForPassThroughText(t *testing.T) {
	content := "# 标题\n\n正文一段\n\n正文二段"
	result := &types.ReadResult{MarkdownContent: content}
	attachStructureBlocks(context.Background(), "md", []byte(content), result)
	require.Len(t, result.SourceBlocks, 3)
	assert.Equal(t, types.SourceLocatorText, result.SourceBlocks[1].Locator.Type)

	// A parser that rewrote the text gets no text locators.
	rewritten := &types.ReadResult{MarkdownContent: "different"}
	attachStructureBlocks(context.Background(), "txt", []byte(content), rewritten)
	assert.Empty(t, rewritten.SourceBlocks)

	// Blocks a parser already reported are kept.
	kept := &types.ReadResult{MarkdownContent: content, SourceBlocks: []types.SourceBlock{{Start: 0, End: 1}}}
	attachStructureBlocks(context.Background(), "md", []byte(content), kept)
	assert.Len(t, kept.SourceBlocks, 1)

	// Viewers decode without the BOM, so text offsets start after it while
	// the blocks still cover the markdown that holds it.
	withBOM := "\ufeff正文一段\n\n正文二段"
	bom := &types.ReadResult{MarkdownContent: withBOM}
	attachStructureBlocks(context.Background(), "txt", []byte(withBOM), bom)
	require.Len(t, bom.SourceBlocks, 2)
	assert.Equal(t, 1, bom.SourceBlocks[0].Start)
	assert.Equal(t, 0, bom.SourceBlocks[0].Locator.Start)
	assert.Equal(t, 6, bom.SourceBlocks[1].Locator.Start)
	assert.Equal(t, 7, bom.SourceBlocks[1].Start)
}

func TestTranscriptWithSegments(t *testing.T) {
	text, blocks := transcriptWithSegments(&asr.TranscriptionResult{
		Text: "你好世界。再见。",
		Segments: []asr.Segment{
			{Start: 0, End: 1.5, Text: " 你好世界。"},
			{Start: 1.5, End: 2.25, Text: "再见。"},
		},
	})
	assert.Equal(t, "你好世界。\n再见。", text)
	require.Len(t, blocks, 2)
	assert.Equal(t, 6, blocks[1].Start)
	assert.Equal(t, int64(1500), blocks[1].Locator.StartMs)
	assert.Equal(t, int64(2250), blocks[1].Locator.EndMs)

	text, blocks = transcriptWithSegments(&asr.TranscriptionResult{Text: "plain"})
	assert.Equal(t, "plain", text)
	assert.Nil(t, blocks)
}

func TestSplitTimedChunksKeepsOneAudioRangePerCaption(t *testing.T) {
	text := "第一段。\n第二段。\n第三段。"
	blocks := timedSourceBlocks([]types.SourceBlock{
		{Start: 0, End: 4, Locator: types.SourceLocator{Type: types.SourceLocatorTime, StartMs: 120, EndMs: 20000}},
		{Start: 5, End: 9, Locator: types.SourceLocator{Type: types.SourceLocatorTime, StartMs: 20180, EndMs: 40000}},
		{Start: 10, End: 14, Locator: types.SourceLocator{Type: types.SourceLocatorTime, StartMs: 40060, EndMs: 60000}},
	})
	chunks := splitTimedChunks(text, blocks, chunker.SplitterConfig{ChunkSize: 512})
	require.Len(t, chunks, 3)
	assert.Equal(t, "第一段。\n", chunks[0].Content)
	assert.Equal(t, "第二段。\n", chunks[1].Content)
	assert.Equal(t, "第三段。", chunks[2].Content)
	index := sourceloc.NewIndex(text, blocks)
	for i, chunk := range chunks {
		locators := index.Locators(chunk.Start, chunk.End)
		require.Len(t, locators, 1)
		assert.Equal(t, blocks[i].Locator.StartMs, locators[0].StartMs)
	}
}

func TestTimedSourceBlocksAndParentMapping(t *testing.T) {
	blocks := timedSourceBlocks([]types.SourceBlock{
		{Start: 5, End: 15, Locator: types.SourceLocator{Type: types.SourceLocatorTime}},
		{Start: 0, End: 10, Locator: types.SourceLocator{Type: types.SourceLocatorTime}},
		{Start: 20, End: 20, Locator: types.SourceLocator{Type: types.SourceLocatorTime}},
	})
	require.Len(t, blocks, 2)
	assert.Equal(t, 0, blocks[0].Start)
	assert.Equal(t, 10, blocks[1].Start)
	assert.Equal(t, 15, blocks[1].End)

	parents := []types.ParsedParentChunk{{Start: 0, End: 9}, {Start: 9, End: 20}}
	assert.Equal(t, 1, parentIndexForTimedChunk(chunker.Chunk{Start: 10, End: 15}, parents))
	assert.Equal(t, 0, parentIndexForTimedChunk(chunker.Chunk{Start: 2, End: 8}, parents))
	assert.Equal(t, -1, parentIndexForTimedChunk(chunker.Chunk{Start: 2, End: 8}, nil))
}

func TestTimedSummaryChunkIsNotSearchable(t *testing.T) {
	text := &types.Chunk{ChunkType: types.ChunkTypeText, SourceLocators: types.SourceLocators{
		{Type: types.SourceLocatorTime, StartMs: 120, EndMs: 20000},
	}}
	plain := &types.Chunk{ChunkType: types.ChunkTypeSummary}
	assert.True(t, chunksHaveTimedSourceLocators([]*types.Chunk{text}))
	assert.False(t, chunksHaveTimedSourceLocators([]*types.Chunk{plain}))

	summary := &types.Chunk{ChunkType: types.ChunkTypeSummary, IsEnabled: true}
	markTimedSummaryChunk(summary, true)
	assert.True(t, isTimedSummaryChunk(summary))
	assert.False(t, isTimedSummaryChunk(plain))
	markTimedSummaryChunk(text, true)
	assert.False(t, isTimedSummaryChunk(text))
}

func TestBuildSourceIndexFollowsRewritesAndPlacesImages(t *testing.T) {
	parsed := "第一页文字\r\n\r\n![p2](images/p2.jpg)"
	final := "第一页文字\n\n![p2](local://tenant/p2.jpg)"
	blocks := []types.SourceBlock{
		{Start: 0, End: 5, Locator: types.SourceLocator{Type: types.SourceLocatorPDF, Page: 1}},
		{Start: 9, End: len([]rune(parsed)), Locator: types.SourceLocator{Type: types.SourceLocatorPDF, Page: 2}},
	}
	images := []docparser.StoredImage{{ServingURL: "local://tenant/p2.jpg"}}
	idx := buildSourceIndex(parsed, blocks, final, images)
	require.NotNil(t, idx)
	locs := idx.Locators(0, 5)
	require.Len(t, locs, 1)
	assert.Equal(t, "第一页文字", locs[0].Quote)
	require.Len(t, images[0].SourceLocators, 1)
	assert.Equal(t, 2, images[0].SourceLocators[0].Page)

	assert.Nil(t, buildSourceIndex("x", nil, "x", nil))
}

func TestVoiceReadResult(t *testing.T) {
	raw, err := voiceSegments(`[{"text":"校对","start":0,"end":0},{"text":"原话","start":3.25,"end":4}]`)
	require.NoError(t, err)
	k := &types.Knowledge{Channel: "v-voice", Source: "voice:1"}
	k.Metadata, err = mergeKnowledgeMetadata(nil, map[string]string{"voice_segments": raw})
	require.NoError(t, err)
	r, err := voiceReadResult(k)
	require.NoError(t, err)
	require.Equal(t, "校对\n原话", r.MarkdownContent)
	require.Len(t, r.SourceBlocks, 1)
	require.Equal(t, 3, r.SourceBlocks[0].Start)
	require.Equal(t, int64(3250), r.SourceBlocks[0].Locator.StartMs)
	_, err = voiceSegments("[]")
	require.Error(t, err)
}

func TestVoiceImportAndReindex(t *testing.T) {
	h := newReparseE2EHarness(t)
	migration, e := os.ReadFile("../../../migrations/sqlite/000077_voice_source.up.sql")
	require.NoError(t, e)
	require.NoError(t, h.db.Exec(string(migration)).Error)
	ctx := context.WithValue(h.writeCtx(), types.UserIDContextKey, "alice")
	f, err := bytesToFileHeader([]byte("RIFF audio fixture"), "meeting.wav")
	require.NoError(t, err)
	submit := func(text, version string) (*types.Knowledge, string) {
		k, act, e := h.svc.VoiceTranscript(ctx, h.kb.ID, "record", f, `[{"start":2,"end":4,"text":"`+text+`"}]`, version, false)
		require.NoError(t, e)
		return k, act
	}
	k, act := submit("alphauniquev1token", "")
	require.Equal(t, "created", act)
	duplicate, act := submit("alphauniquev1token", "")
	require.Equal(t, "existing", act)
	require.Equal(t, k.ID, duplicate.ID)
	process := func(text string) {
		tasks := h.queue.takeTasks(types.TypeDocumentProcess)
		require.Len(t, tasks, 1)
		require.NoError(t, h.svc.ProcessDocument(ctx, tasks[0]))
		var chunks []types.Chunk
		require.NoError(t, h.db.Where("knowledge_id = ?", k.ID).Find(&chunks).Error)
		require.NotEmpty(t, chunks)
		require.Contains(t, chunks[0].Content, text)
		require.NotEmpty(t, chunks[0].SourceLocators)
		// This queue fixture captures post-processing instead of running an external worker.
		require.NotEmpty(t, h.queue.takeTasks(types.TypeKnowledgePostProcess))
		require.NoError(t, h.db.Model(&types.Knowledge{}).Where("id = ?", k.ID).Update("parse_status", types.ParseStatusCompleted).Error)
	}
	process("alphauniquev1token")
	prev, act := submit("secondterm", "")
	require.Equal(t, "changed", act)
	next, act := submit("secondterm", prev.GetMetadata()["voice_version"])
	require.Equal(t, "updated", act)
	require.Equal(t, k.ID, next.ID)
	process("secondterm")
	other, act, err := h.svc.VoiceTranscript(context.WithValue(ctx, types.UserIDContextKey, "bob"), h.kb.ID, "record", nil, "", "", false)
	require.NoError(t, err)
	require.Nil(t, other)
	require.Equal(t, "missing", act)
	_, act = submit("stale", prev.GetMetadata()["voice_version"])
	require.Equal(t, "changed", act)
	down, e := os.ReadFile("../../../migrations/sqlite/000077_voice_source.down.sql")
	require.NoError(t, e)
	require.NoError(t, h.db.Exec(string(down)).Error)
}
