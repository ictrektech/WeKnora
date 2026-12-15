# Import transcripts and play cited audio

Open Speech transcription in V-Voice on the same VOS. Record or upload audio, review the captions, then choose Import to HybRAG next to Export. Check the destination and audience before confirming. The named button reuses your last selection. Its arrow changes the destination. Select history entries for batch import. Attach the matching original file if a recording is missing. Readers of the destination can listen to the independent copy after the V-Voice record is deleted.

When the status says Ready for questions, ask a question with this knowledge base selected. Open the cited source in HybRAG and choose Play excerpt. Playback stops at the end of the interval. Resume using the native player. Without reliable timestamps, play the full recording. Direct audio uploads to HybRAG require a configured speech recognition model that supplies segments for precise timing. V-Voice imports reuse edited captions without running recognition again.

New imports use punctuation and pauses to narrow playback when word timings match the reviewed text. Unmatched captions retain their original time ranges. Existing documents keep their index until you reimport and confirm the update.

## API and permissions

See API documentation in either app. The current VOS session uses OAuth2 authorization code with PKCE. Send Authorization: Bearer <token> and keep tokens out of URLs. For direct service access strip the /app/com.ictrek.hybrag or /app/com.ictrek.v-voice prefix below. Use a writable document knowledge base in the current workspace. With role enforcement, its creator or an administrator can import. Temporary, note-managed, FAQ and wiki bases are excluded.

- GET /app/com.ictrek.hybrag/api/v1/knowledge-bases?voice_targets=1 returns {"voice_targets":[{"id":"kb1","name":"Meetings"}]} or an empty list. Omitting this flag uses the ordinary list endpoint. No pagination or sorting is required.
- POST /app/com.ictrek.hybrag/api/v1/knowledge-bases/{id}/knowledge/voice takes multipart/form-data. Use a listed base id and a nonempty record ID scoped to the user (128 bytes maximum). Include file (mp3, wav, m4a, flac or ogg up to MAX_FILE_SIZE_MB, default 500 MiB) and captions (JSON array string up to 8 MiB, 1–20000 entries). Each entry has nonempty text up to 16000 bytes and numeric start and end in seconds, default 0, at most 100000000. Negative starts, invalid intervals and a single whole-file caption starting at zero retain the text without a precise time. To confirm an edit, pass the returned version as expected. To reindex a failed or cancelled document send just record and retry=true, otherwise retry defaults to false.
- GET /app/com.ictrek.hybrag/api/v1/knowledge-bases/{id}/knowledge/voice/{record} returns the current user's receipt. The UI polls indexing records about every three seconds. Batch imports submit individual requests. Accepted work survives navigation. Retry interrupted transfers. No separate cancellation endpoint is provided.
- HTTP 200 JSON example {"action":"created","id":"doc1","version":"…","status":"pending","ready":false}. id identifies the document, version is a content version string, ready indicates availability for questions. Actions are created, existing, changed (confirm update), updated, busy (wait), audio_changed (check original), retry (requeued). A missing record returns only {"action":"missing"}. One live document per user, knowledge base and source record. Separate destinations are independent.
- Status values are pending, processing, finalizing (optional enrichment), completed, failed, cancelled and deleting. Enabled finalizing or completed documents are ready. Retry failed items separately. Resolve permission and quota issues first. For 400 check inputs, 401 sign in again, 403 check permissions, 404 check app version and target, 413 reduce size. After a timeout or server error query status before retrying.
- Internal V-Voice transport uses GET /app/com.ictrek.v-voice/studio-api/import-scope returning {"scope":"opaque user key"}. POST /app/com.ictrek.v-voice/studio-api/transcript-media?id={record}&ext=.wav&restore=1 takes raw media up to 500 MiB. ext includes the dot. restore=1 checks available duration when attaching missing media, omit or set 0 for new recordings. Only audio is retained from videos. Returns the transcript with id, name, fileName, audioFile, duration in seconds, language, excerpt, createdAt and optional updatedAt and videoFile. Empty optional fields may be omitted. 404 record unavailable, 409 already attached or changed, 422 invalid media or duration mismatch, 507 storage unavailable.

## Example

```sh
curl -H "Authorization: Bearer $VOS_TOKEN" -F record=meeting1 -F file=@meeting.wav \
  -F 'captions=[{"start":12.5,"end":18,"text":"Launch on Friday"}]' \
  "$VOS_ORIGIN/app/com.ictrek.hybrag/api/v1/knowledge-bases/$KB_ID/knowledge/voice"
```
