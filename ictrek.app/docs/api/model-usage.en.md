# Model references and bulk replacement

In Settings → Model management, use the model card’s … → View references / Bulk replace. A blocked deletion also opens references. Workspace admins and owners can choose an active model of the same type. All editable resources start selected. Uncheck exceptions and use Replace only to retain the source. Replace and delete requires the full selection and confirmation. The transaction checks remaining references and rolls back on failure. Changes affect future calls and preserve existing documents, summaries, indexes and workspace defaults. Use Open settings for individual edits.

Only the owner may manage a personal model. Shared models cannot be replaced with personal ones. Built-ins cannot be deleted. Vision bindings require vision support. Embeddings require separate index migration. Private and managed archive bases count toward totals and block deletion but are hidden. Add or enable a compatible model if no candidate appears. See Settings → API documentation → Model references and bulk replacement.

## HTTP API

Find your installed address in Settings → API integration. The example uses VOS. Direct access defaults to http://<HOST>:29081/api/v1 if exposed. Use a workspace admin or owner Bearer token. API keys must also meet the model route’s full access and manage_models requirements. Paths below are relative to the API base. The required id string identifies the source model. No query parameters. Send and receive JSON.

### GET /models/{id}

Details are available before a download finishes. HTTP 200 data.status can be active, downloading, download_failed or unavailable. Only local sources require a download. Remote configurations with download states show “Invalid status”. A visible configuration may still be unavailable for inference.

### DELETE /models/{id}

Choose Delete on the model card and confirm. Personal models require their owner. Shared models require a workspace admin or owner. Built-ins are protected. No request body. Pending, failed and unavailable models can be deleted. HTTP 200 returns {"success":true,"message":"Model deleted"}. Successful deletion cancels the matching pull in the current application process and preserves shared Ollama weights. Remaining references return 400/2300 and leave the download running. Use the endpoints below to replace references.

### GET /models/{id}/usages

This endpoint has no body or pagination. data.knowledge_bases and agents are arrays of resources with string id, name and an ordered string array bindings. knowledge_base_total and agent_total are integer counts. long_term_memory.bindings lists workspace memory uses. Empty lists are [].

### POST /models/{id}/replace

This endpoint requires target_id (a different model ID string) and selected (at least one item from data). Keep each selected id and its entire ordered bindings list. Names and counts are ignored and optional. Omit unselected groups. Boolean delete_source defaults to false. Set true to remove the source after replacement. Results are synchronous.
- Knowledge bases use summary_model, question_model, wiki_synthesis_model, auto_tag_model, image_processing_model, vlm_model, asr_model and embedding_model. Agents use chat_model, query_understand_model, follow_up_model, rerank_model, vlm_model and asr_model. Memory uses extract_model and embedding_model. embedding_model is read-only.

Errors include explanatory error.message and nullable details. For 400/1000 review inputs, compatibility and built-in restrictions. For 401/1001 authenticate again, 403/1002 check permissions, 404/1003 check model visibility, 409/1005 refresh and review references, 500/1007 check service logs. Existing DELETE /models/{id} still blocks referenced models with 400/2300 and up to 50 items per resource group. After a timeout check state before retrying a write.



```sh
BASE='https://<VOS_HOST>:<VOS_PORT>/app/com.ictrek.hybrag/api/v1'
curl -H "Authorization: Bearer $TOKEN" "$BASE/models/old/usages"
```

HTTP 200

```json
{"success":true,"data":{"knowledge_bases":[{"id":"kb1","name":"Manual","bindings":["summary_model"]}],"knowledge_base_total":1,"agents":[],"agent_total":0,"long_term_memory":{"bindings":[]}}}
```

```sh
curl -X POST "$BASE/models/old/replace" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"target_id":"new","delete_source":false,"selected":{"knowledge_bases":[{"id":"kb1","bindings":["summary_model"]}]}}'
```

HTTP 200

```json
{"success":true}
```

HTTP 409

```json
{"success":false,"error":{"code":1005,"message":"Model references changed. Refresh and review the selection.","details":null}}
```
