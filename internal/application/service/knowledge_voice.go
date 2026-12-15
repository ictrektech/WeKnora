package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"strings"
	"sync"

	werrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/models/asr"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/utils"
)

// Serialize edits for one source; the database unique index also fences concurrent inserts.
var voiceLocks [128]sync.Mutex

func voiceReadResult(k *types.Knowledge) (*types.ReadResult, error) {
	if k.Channel != "v-voice" || !strings.HasPrefix(k.Source, "voice:") {
		return nil, nil
	}
	var segments []asr.Segment
	if err := json.Unmarshal([]byte(k.GetMetadata()["voice_segments"]), &segments); err != nil {
		return nil, err
	}
	text, blocks := transcriptWithSegments(&asr.TranscriptionResult{Segments: segments})
	if text == "" {
		return nil, werrors.NewBadRequestError("Empty transcript")
	}
	return &types.ReadResult{MarkdownContent: text, SourceBlocks: blocks}, nil
}

func voiceSegments(raw string) (string, error) {
	var segments []asr.Segment
	if len(raw) > 8<<20 || json.Unmarshal([]byte(raw), &segments) != nil || len(segments) == 0 || len(segments) > 20000 {
		return "", werrors.NewBadRequestError("Invalid transcript")
	}
	for i := range segments {
		seg := &segments[i]
		seg.Text = strings.TrimSpace(seg.Text)
		if seg.Text == "" || len(seg.Text) > 16000 || seg.End > 1e8 || seg.Start > 1e8 {
			return "", werrors.NewBadRequestError("Invalid caption")
		}
	}
	// A single whole-file fallback does not locate a particular sentence.
	if len(segments) == 1 && segments[0].Start == 0 {
		segments[0].End = 0
	}
	data, err := json.Marshal(segments)
	return string(data), err
}

func (s *knowledgeService) VoiceTranscript(ctx context.Context, kbID, recordID string, file *multipart.FileHeader, captions, expected string, retry bool) (*types.Knowledge, string, error) {
	user := types.CallerFromContext(ctx).UserID
	if user == "" {
		user, _ = types.UserIDFromContext(ctx)
	}
	if user == "" || recordID == "" || len(recordID) > 128 {
		return nil, "", werrors.NewBadRequestError("Invalid transcript identity")
	}
	tenant := ctx.Value(types.TenantIDContextKey).(uint64)
	key := sha256.Sum256([]byte(user + "\x00" + kbID + "\x00" + recordID))
	source := fmt.Sprintf("voice:%x", key)
	lock := &voiceLocks[int(key[0])%len(voiceLocks)]
	lock.Lock()
	defer lock.Unlock()
	lookup := func() (*types.Knowledge, error) {
		_, k, err := s.repo.CheckKnowledgeExists(ctx, tenant, kbID, &types.KnowledgeCheckParams{Type: "voice", ExternalID: source})
		return k, err
	}
	k, err := lookup()
	if err != nil {
		return nil, "", err
	}
	if file == nil {
		if k == nil {
			return nil, "missing", nil
		}
		if retry && (k.ParseStatus == types.ParseStatusFailed || k.ParseStatus == types.ParseStatusCancelled) {
			next, e := s.ReparseKnowledge(ctx, k.ID, nil)
			return next, "retry", e
		}
		return k, "existing", nil
	}
	if file.Size <= 0 || !IsAudioType(getFileType(file.Filename)) {
		return nil, "", werrors.NewBadRequestError("Unsupported audio file")
	}
	segments, err := voiceSegments(captions)
	if err != nil {
		return nil, "", err
	}
	hash, err := calculateFileHash(file)
	if err != nil {
		return nil, "", err
	}
	version := fmt.Sprintf("%x", sha256.Sum256([]byte(hash+"\x00"+file.Filename+"\x00"+segments)))
	meta := map[string]string{"voice_segments": segments, "voice_version": version}
	if k == nil {
		if expected != "" {
			return nil, "missing", nil
		}
		created, e := s.createKnowledgeFromFile(ctx, kbID, file, meta, nil, "", nil, "v-voice", nil, nil, source)
		if e != nil {
			if concurrent, readErr := lookup(); readErr == nil && concurrent != nil {
				if concurrent.GetMetadata()["voice_version"] != version {
					return concurrent, "changed", nil
				}
				return concurrent, "existing", nil
			}
		}
		return created, "created", e
	}
	current := k.GetMetadata()["voice_version"]
	if current == version {
		return k, "existing", nil
	}
	if expected == "" || expected != current {
		return k, "changed", nil
	}
	if k.ParseStatus == types.ParseStatusProcessing || k.ParseStatus == types.ParseStatusPending || k.ParseStatus == types.ParseStatusDeleting {
		return k, "busy", nil
	}
	if hash != k.FileHash {
		return k, "audio_changed", nil
	}
	title, valid := utils.ValidateInput(file.Filename)
	if !valid {
		return nil, "", werrors.NewBadRequestError("Invalid title")
	}
	merged, err := mergeKnowledgeMetadata(k.Metadata, meta)
	if err != nil {
		return nil, "", err
	}
	if err = s.repo.UpdateKnowledgeColumns(ctx, k.ID, map[string]interface{}{"metadata": merged, "title": title}); err != nil {
		return nil, "", err
	}
	updated, err := s.ReparseKnowledge(ctx, k.ID, nil)
	if err != nil {
		_ = s.repo.UpdateKnowledgeColumns(context.WithoutCancel(ctx), k.ID, map[string]interface{}{"metadata": k.Metadata, "title": k.Title})
	}
	return updated, "updated", err
}
