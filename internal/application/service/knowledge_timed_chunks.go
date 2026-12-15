package service

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/Tencent/WeKnora/internal/infrastructure/chunker"
	"github.com/Tencent/WeKnora/internal/types"
)

// timedSourceBlocks returns the time blocks of an automatic transcript in
// source order. Overlapping blocks are clamped so every chunk has one
// unambiguous audio interval.
func timedSourceBlocks(blocks []types.SourceBlock) []types.SourceBlock {
	out := make([]types.SourceBlock, 0, len(blocks))
	for _, block := range blocks {
		if block.Locator.Type != types.SourceLocatorTime || block.End <= block.Start {
			continue
		}
		out = append(out, block)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	previousEnd := 0
	for i := range out {
		if out[i].Start < previousEnd {
			out[i].Start = previousEnd
		}
		if out[i].End <= out[i].Start {
			out[i].End = out[i].Start
			continue
		}
		previousEnd = out[i].End
	}
	return out
}

// splitTimedChunks splits a transcript at its timed caption boundaries.
// Generic chunking may put a whole short transcript into one chunk; a
// citation would then only be able to select that chunk and always play its
// first caption. Splitting per caption keeps each retrieved passage tied to
// the audio interval that actually contains it.
func splitTimedChunks(content string, blocks []types.SourceBlock, cfg chunker.SplitterConfig) []chunker.Chunk {
	runes := []rune(content)
	var out []chunker.Chunk
	for _, block := range blocks {
		start, end := max(block.Start, 0), min(block.End, len(runes))
		if end <= start || strings.TrimSpace(string(runes[start:end])) == "" {
			continue
		}
		text := string(runes[start:end])
		if cfg.ChunkSize <= 0 || len([]rune(text)) <= cfg.ChunkSize {
			out = append(out, chunker.Chunk{
				Content: text,
				Seq:     len(out),
				Start:   start,
				End:     end,
			})
			continue
		}
		for _, part := range chunker.Split(text, cfg) {
			out = append(out, chunker.Chunk{
				Content:       part.Content,
				ContextHeader: part.ContextHeader,
				Seq:           len(out),
				Start:         start + part.Start,
				End:           start + part.End,
			})
		}
	}
	// Keep the chunks contiguous in source order so document reconstruction
	// (summaries, exports) retains the separators between captions.
	for i := range out {
		next := len(runes)
		if i+1 < len(out) {
			next = out[i+1].Start
		}
		if next > out[i].End {
			out[i].Content += string(runes[out[i].End:next])
			out[i].End = next
		}
	}
	return out
}

// parentIndexForTimedChunk returns the parent chunk that contains child, or
// the closest parent before it when the offsets do not nest exactly.
func parentIndexForTimedChunk(child chunker.Chunk, parents []types.ParsedParentChunk) int {
	if len(parents) == 0 {
		return -1
	}
	for i, parent := range parents {
		if child.Start >= parent.Start && child.End <= parent.End {
			return i
		}
	}
	index := 0
	for i, parent := range parents {
		if child.Start >= parent.Start {
			index = i
		}
	}
	return index
}

// chunksHaveTimedSourceLocators reports whether a document was built from
// timed content such as an audio transcript.
func chunksHaveTimedSourceLocators(chunks []*types.Chunk) bool {
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		for _, locator := range chunk.SourceLocators {
			if locator.Type == types.SourceLocatorTime && locator.EndMs > locator.StartMs {
				return true
			}
		}
	}
	return false
}

// Timed documents generate a summary chunk for the document overview, but a
// summary has no audio interval of its own. Marking it keeps it out of the
// retrieval index so answers cite the timed transcript chunks instead of a
// summary that cannot be played back.
func markTimedSummaryChunk(chunk *types.Chunk, timed bool) {
	if chunk == nil || !timed || chunk.ChunkType != types.ChunkTypeSummary {
		return
	}
	chunk.Metadata = types.JSON([]byte(`{"timed_source":true}`))
}

func isTimedSummaryChunk(chunk *types.Chunk) bool {
	if chunk == nil || chunk.ChunkType != types.ChunkTypeSummary || len(chunk.Metadata) == 0 {
		return false
	}
	var metadata struct {
		TimedSource bool `json:"timed_source"`
	}
	return json.Unmarshal(chunk.Metadata, &metadata) == nil && metadata.TimedSource
}
