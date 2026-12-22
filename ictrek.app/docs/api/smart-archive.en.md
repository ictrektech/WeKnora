# Smart Archive and API

## Workflow

An administrator enables Settings → Integrations → Smart Archive. Upgrades copy the effective Legal Workspace setting once. Existing records remain in the default folder. New workspaces start disabled. Turning off Smart Archive pauses access and reminder delivery while retaining records and files.

Open Smart Archive, select a folder, then import PDF, Word, Excel, JPG, PNG or WEBP files. A directory upload preserves its hierarchy. Wait for uploads to finish before leaving. Each submitted file continues processing independently. Retry failed files individually. Identical content in a different folder receives an independent record. Empty permissions inherit access. A child folder can only narrow access.

Under Settings, configure OCR, extraction, assistant, embedding and optional reranking models. Embedding changes affect new indexes. Generate a draft from samples or pasted text, test it and confirm the fields, validation and reminder lead times before saving. Prior versions stay intact. To update historical records, select a template and records and run extraction again. Manual values take precedence.

Check evidence and associations in Review. Confirm reminders separately to activate them at 09:00 in the workspace timezone, adjusted by the selected lead time. Existing drafts remain inactive. Keep reminders on for partial returns. Close all active reminders only when the record is settled. Follow numbered sources in the assistant to verify answers. Lists show up to 500 items and search starts with 100. Narrow large selections to fit the evidence window.

## Workspace API

Paths below are relative to /api/v1/archive under the application base path. Use the active workspace web session. Requests use JSON except multipart uploads. Successful responses contain success=true and data. Viewer reads, Contributor edits, Admin manages access, models, templates, restoration and deletion. Folder roles cannot exceed workspace permissions.

| Method and path | Request and result |
| --- | --- |
| GET, PUT /access | Read or submit {"enabled":true}. Returns the effective setting. Available while disabled. |
| GET /workspace | Returns folders, editable folder IDs and templates by descending version. Empty ID selects the default folder. |
| POST /folders, PUT /folders/:id | Supply name, parent_id and members. The members JSON string maps user IDs to view or edit. An empty object inherits permissions. Updates change the name and grants only. |
| POST /templates | Supply name and a definition JSON string containing fields and states. Fields use name, kind, hint, required, pattern and optional days from 0 through 3650. Creates a version. |
| POST /samples | Multipart file. Returns text up to 18000 characters without creating a record. |
| POST /assistant | Submit question, ids and mode. Use ask with 1–500 accessible IDs, or template and test with sample text. Returns answer and ids. |
| GET, PATCH /settings | Configure extraction_model_id, text_model_id, assistant_model_id, embedding_model_id, rerank_model_id, timezone and trash_retention_days. Empty model values use defaults or disable reranking. |
| POST /import-batches | Multipart files with optional folder_id and template_id query parameters. Returns 202 and a batch. GET /import-batches/:id for progress or append /events for SSE. |
| GET /documents, GET /documents/:id | Filter by q, archived=true or trash=true. Returns records or a single detail. |
| GET /documents/:id/history | Returns parsed text and changes with actor and timestamp. |
| PATCH /documents/:id/metadata | Optional tags, status, review, close, template_id, link (target ID), reject. Closing ends all active reminders on this record. |
| PATCH /documents/:id | Send manual corrections by field name. POST /documents/:id/retry-extraction reprocesses a record. |
| GET /customers, PATCH /customers/:id | List visible organizations or update name, aliases, roles and notes. |
| POST /reminder-candidates/:id/create | Send offset_days, time and assignee_id. Confirmation activates the reminder and repeated confirmation returns it. |
| GET /notifications | Set unread=true for unread notices. POST /notifications/:id/read marks a notice read. |

Example from a signed-in browser on the same origin

```js
await fetch('/api/v1/archive/assistant', {
  method: 'POST',
  headers: {'Content-Type':'application/json', Authorization:'Bearer <token>'},
  body: JSON.stringify({mode:'ask', ids:['<document-id>'], question:'When is the return due?'})
})
```

On 400 check fields, dates and status. On 401 sign in again. On 403 verify the switch and folder access. On 404 refresh sources. On 409 check folder names or template versions. On 5xx check models and storage before retrying. Check for an existing version before repeating a template submission.
