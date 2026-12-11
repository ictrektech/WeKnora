# VOS API contracts, keys and lifecycle

## V-Note embedding selection and refusal retries

`POST /api/v1/vnote/import-note` is an integration protocol endpoint requiring
the bound current user's proof and a one-use source ticket body
`{"ticket":"<one-use ticket>"}`. New managed KBs prefer the workspace embedding
default, then the deployment default. Without either, exactly one active
YAML-managed built-in embedding may be selected. Ambiguous or unselected custom
models require an explicit default. Existing KBs retain their model.

Only a missing-model refusal before staging or enqueueing the current request
returns HTTP 422 with
`{"code":"vnote_embedding_unavailable","accepted":false,"error":"Configure an active default embedding model, then retry"}`.
`code` is the fixed refusal code, `accepted` is always `false`, and `error` is an
explanation string. The source may retry after fixing model settings. Other
422s, timeouts and lost responses do not prove that no task was accepted. Never
clear an uncertain attempt directly: for a legacy manual run, save the same
settings, wait for control delivery, then Sync now. Running model tasks retain
their processing slot. The computed read-only KB response marker
`managed_source="vnote"` is omitted for ordinary KBs; managed cards open the
document view without requiring a summary model.

## First V-Note account association

For a legacy account, open Settings → User Profile → Associate VOS account and
confirm that the current HybRAG account belongs to you, then retry V-Note Personal
center → Integrations → HybRAG. Association does not start synchronization, enable
background delegation, read notes or move knowledge bases. A newly created account
with a strictly verified VOS user is associated in the account-creation transaction.
Existing accounts are never associated merely by matching names.

The client calls `POST /auth/vos-identity`, relative to the API base below, with
`Content-Type: application/json`, `Authorization: Bearer <current HybRAG user JWT>`
and `{"access_token":"<fresh VOS user access token>"}`. The only body field,
`access_token`, is required, 1–16384 characters; the body limit is 32768 bytes.
Both proofs are required. Service tokens, disabled users and unverifiable VOS
proofs are rejected. The JWT selects the HybRAG user; no target user ID, username
or workspace ID is accepted. Repeating the same association succeeds. An existing
different association on either side is never overwritten.

Success is HTTP 200, `{"success":true,"data":{"bound":true}}`, with
`Cache-Control: no-store`. HTTP 400 means invalid/missing body; 401 means an invalid
HybRAG session or VOS user proof; 403 means VOS authentication is disabled.
HTTP 409 with `code: "identity_conflict"` requires administrator review. Storage
failure returns 500; an unavailable binding service returns 503. The common error
envelope below applies to 400/401/403/500; 409/503 return `success:false` with an
explanation. Retry after restoring the session/service; retries never overwrite a
conflict. API keys and background grants cannot replace these user proofs. The
frontend does not persist the VOS proof.

## Entry and complete field reference

Open **Settings → API documentation** for the existing full chapter library, then **Full contract / 完整字段** for searchable native operation parameters, body types, response schemas and shared definitions. Production disables `/swagger` when `GIN_MODE=release`; the shipped documentation uses the version-matched schema bundled at build time instead of requiring an administrator to enable development mode. The catalogue below includes every operation declared in that native Swagger specification; application policy and live routes remain authoritative for newly introduced or intentionally open-ended integration payloads. Do not treat a generic provider/tool payload as a new universally fixed schema.

VOS base is normally `https://<VOS_HOST>:<VOS_PORT>/app/com.ictrek.hybrag/api/v1`. Direct API default mapping, when installed, is `http://<HOST>:29081/api/v1`, frontend29080; actual installation parameters can change or omit these mappings. Backend native listen8080 is not a universal externally reachable port. The API Integration settings show the correct installed address. Never use a developer SSH alias as an API hostname.

## User identity and access scope

External callers may use `X-API-Key: $HYBRAG_KEY` or an authorized VOS/OAuth user token in `Authorization: Bearer $VOS_ACCESS_TOKEN`. The app verifies/maps the user and applies membership, capability and knowledge-base scope. OAuth password grant is not supported: use the existing authorization-code/Fastpath flow or the authorized VOS login endpoint for command-line access. Do not put passwords, tokens or returned secrets in logs.

A personal Key belongs to the user, not to all workspace data. Regular users may select `retrieve`, `chat`, `ingest`, with allowed knowledge-base IDs; they cannot obtain full workspace/platform permissions merely by owning a personal space. Platform administrators with `CanAccessAllTenants=true` may create workspace-level keys. API Key routes are deny-by-default unless an explicit policy grants them; a full-access workspace Key is not an unrestricted platform administrator. System-scoped keys and MCP endpoint tokens have separate scopes, endpoints and permission requirements.

HybRAG Keys are not V-Scheduler inference keys or upstream vendor credentials. Configuring an upstream once in Scheduler does not remove HybRAG's own KB/session authorization.

## Creating, editing and revoking user/workspace Keys

Use the current authorized user session/VOS Bearer for management. Path `id` is the numeric workspace ID; `key_id` is the numeric key record ID, not the secret. Do not copy another tenant's ID.

| Method/path | Request | Success |
| --- | --- | --- |
| GET `/tenants/{id}/api-keys` | Current user and workspace scope | 200 `{success:true,data:KeyRecord[]}` |
| POST `/tenants/{id}/api-keys` | JSON `name:string,full_access:boolean,knowledge_base_ids:string[],capabilities:string[],expires_at_unix?:integer` | 201 `{success:true,data:KeyRecord & {token:string}}` |
| PUT `/tenants/{id}/api-keys/{key_id}` | Same configurable fields as creation | 200 `{success:true,data:KeyRecord}` |
| DELETE `/tenants/{id}/api-keys/{key_id}` | No body | 200 `{success:true}` (not204) |

KeyRecord fields: `id:integer,scope_type:string,owner_user_id?:string,name:string,api_key:string,full_access:boolean,knowledge_base_ids:string[],capabilities:string[],last_used_at?:date-time,expires_at?:date-time,created_at:date-time`. Creation returns the generated secret in both `data.token` and `data.api_key`; current authorized list/update responses may also return the stored `api_key` after decryption. **This app is not a one-time-secret-only API**. Protect all management responses; legacy records lacking a retained secret may show an empty value. Encryption at rest does not make the returned secret safe to log.

Creation requires a nonblank name, valid capabilities and, for personal data capabilities, a nonempty allowed KB scope. `expires_at_unix` is Unix **seconds**, must be future on creation; returned date-time fields use their serialized timestamp format. PUT is a full configuration update, not a partial patch: send the complete desired name/access/scope/capability settings; omitted boolean/arrays decode as false/empty and can change authorization. `full_access=true` clears fine-grained capabilities and KB scope and requires eligible administrator authority. PUT changes configuration, not the token value. Rotate by creating a replacement and revoking the old Key. DELETE marks revocation, so it no longer authenticates; it is not a model-unload operation.

## Retrieval, ingestion and conversation lifecycle

For read-only integration, create `retrieve`/`chat` within selected KBs, call `/auth/me` to verify the effective principal, then list visible `/knowledge-bases?creator=all`. Use `knowledge_base_ids` for KBs and `knowledge_ids` for document IDs; do not substitute `document_ids`. `POST /sessions` returns `data.id`; reuse that session for a multi-turn topic and create another for a new topic. `POST /knowledge-chat/{session_id}` accepts JSON `query`, optional `knowledge_base_ids`, `knowledge_ids`, and appropriate channel. Its SSE `data` frames are native `StreamResponse` records; `response_type:"complete"` ends the turn. Errors can occur after HTTP200, so inspect stream records and persist successful final state.

Sessionless `/knowledge-search` retrieves within the allowed scope. Upload/import/manual knowledge creation returns a knowledge/document ID, not proof that parsing/indexing has completed. Poll the matching knowledge/task status. A duplicate upload/URL can return409 with an existing Knowledge in data; do not blindly enqueue duplicate ingestion after a timeout. Stop/delete operations have distinct ownership and side effects; deleting a document is not a generic way to cancel a conversation or unload Scheduler weights. Use the documented task/conversation operations for their actual scope.

Remote file imports have a 10 MB default limit. The backend can set `MAX_FILE_URL_SIZE_MB`. The effective limit is the lower of that value and `MAX_FILE_SIZE_MB`.

`GET /knowledge-bases/{id}/knowledge`, `GET /knowledge/batch`, and `GET /knowledge/{id}` return a read-only `display_status` string on each `Knowledge` object. The value is `partial` when `parse_status=completed` and `summary_status=failed`. The document is searchable and summary generation failed. In every other case the value follows `parse_status`. Filtering, polling, and retries continue to use the original status fields. For example, the `parse_status=completed` filter includes these documents. See the [Knowledge API](../../../website-docs/04-api/02-api-knowledge.en.md#display-status-in-document-responses).

Reparse requests can be scoped to a knowledge base. The path uses `id` for the knowledge base ID and `knowledge_id` for the document ID. Both routes accept JSON and a user session or an `ingest` API key scoped to the knowledge base. The caller must have write permission and be the knowledge base creator or an administrator.

| Method and path | Request | Success |
| --- | --- | --- |
| POST `/knowledge-bases/{id}/knowledge/{knowledge_id}/reparse` | Optional `process_config`. Omitting the body keeps the existing configuration. | 200 with the submitted document in `data` |
| POST `/knowledge-bases/{id}/knowledge/batch-reparse` | Required `ids` with up to 200 nonblank, unique document IDs. Optional `kb_id` must match the path. Optional `process_config` applies to the entire batch. | 200 with `task_id` and `reparse_count` in `data` |

Documents must belong to the knowledge base in the path. An invalid request or scope mismatch returns 400 and insufficient permission returns 403. Poll document parse status after the request returns 200. An omitted or `null` `parser_engine_rules` inherits the knowledge base rules, and `[]` uses the default parser. An omitted or `null` `chunking_config.token_limit` inherits the knowledge base budget, `0` uses character-based chunking, and a positive value overrides the token budget.

```bash
BASE='https://<VOS_HOST>:<VOS_PORT>/app/com.ictrek.hybrag/api/v1'
curl --fail-with-body -H "X-API-Key: $HYBRAG_KEY" "$BASE/auth/me"
curl --fail-with-body -H "X-API-Key: $HYBRAG_KEY" -H 'Content-Type: application/json' \
  -d '{"query":"Find relevant records","knowledge_base_ids":["<kb_id>"]}' "$BASE/knowledge-search"
```

## Payloads, files, pagination and errors

Most JSON success responses use `{success:true,data:...}`, with per-endpoint `total/page/page_size`. Some system endpoints return raw rows/arrays or `{code:0,msg:"success",data:...}`; media, export, SSE and MCP routes have their own content types. Read the operation schema and Content-Type, not one assumed universal envelope. Cursor pagination (audit/runtime/wiki) differs from page pagination; use each response's next_cursor/has_more fields.

Application errors commonly use `{success:false,error:{code,message,details}}`; middleware authentication/RBAC can return `{error:string,code?:string}` and proxy failures can be non-JSON. Permission403 can be tenant, KB scope, route policy or expired/revoked Key; do not “fix” it by selecting an unrelated model. Retry bounded transient failures after restoring dependency/capacity, not permanent validation/auth errors. Queries and uploads have different timeout/idempotency behavior; inspect existing task state before retrying a write.

`/r/:token` and signed file URLs grant only their encoded resource, with expiry; they do not grant broad API access. MCP endpoints use their own issued/rotatable endpoint token and selected tools/KB scope. Admin-only diagnostics and native desktop/dialog actions are not generally callable by scoped API Keys. The existing chapter library documents these specific flows. Regional network restrictions can block foreign API providers even while Scheduler/HybRAG local discovery succeeds; verify upstream connectivity separately from registration and user authorization.
