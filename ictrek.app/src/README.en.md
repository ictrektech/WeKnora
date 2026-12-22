# HybRAG

New installs use `amd-cpu` or `arm-cpu`. To keep installs from 0.1.88 and earlier upgradeable, this package also keeps the legacy `amd`/`arm` profiles; those installs can upgrade directly while retaining app storage. Select the matching old Profile on rollback. Application APIs stay the same.

This document covers the same deployment instructions as `README.zh-CN.md`. The VOS package reuses Model Hub's two prewarmed Ollama runtimes, which stay running, instead of starting HybRAG's own Ollama containers.

## Components

- HybRAG Web frontend
- HybRAG App API
- DocReader document parsing service
- Agent Skills sandbox image
- Redis
- Neo4j knowledge graph database
- External PGV/Postgres dependency
- External Model Hub dependency

## Dependencies

`manifest.yml` requires:

- `com.ictrek.pgv`: the only required installation dependency; packaging resolves its minimum version from the latest published release. Provides Postgres/pgvector at `shared-pgv:5432`.

V-Scheduler and Model Hub are optional. Each available service automatically contributes models without replacing cloud models or user defaults. Cloud-only operation does not require either local service. See the [V-Scheduler application integration guide](https://github.com/ictrektech/V-Scheduler/blob/main/docs/application-integration.md) for its gateway and scheduling contract.

HybRAG's `docker-compose.yml` does not start Model Hub or Postgres.

VOS assigns HybRAG's private `VOS_APP_STORAGE_PATH`; the package stores files, DocReader intermediates, Redis data, and Neo4j data in `files/`, `docreader/`, `redis/`, and `neo4j/` below that root. These private paths are not shown in the install form. Docker sandbox uses the fixed host socket `/var/run/docker.sock`.

## Application Config

Implemented in the installation template: "Document Generation Language" sets `WEKNORA_LANGUAGE`, a `string` that defaults to empty. Leave it blank to follow `Accept-Language` (the request's preferred language); requests without that header fall back to `zh-CN`. Set `zh-CN`, `en-US`, or another language tag to specify the language for document summaries and generated questions. A non-empty value also overrides the request language for built-in agent names and descriptions. Configuration changes take effect for new tasks after recreating the backend container; existing generated content is unchanged.

## VOS User Identity For Other Apps

Other VOS apps should not share or hard-code a workspace-level HybRAG API Key when they need to access HybRAG as the currently opened VOS user. On VOS 1.1+, same-origin iframe apps should use their own OIDC Fastpath client first, then they can call HybRAG business APIs directly with the VOS OIDC app access token:

```http
POST /api/v1/knowledge-chat/{session_id}
Authorization: Bearer <VOS OIDC app access token>
```

HybRAG validates the VOS token and runs the request as the mapped HybRAG user. The caller may also exchange the VOS token for a HybRAG token first:

```http
POST /api/v1/auth/vos-oidc
Authorization: Bearer <VOS OIDC app access token>
```

Older VOS installations may continue to use HybRAG's legacy VOS token exchange endpoint:

```http
POST /api/v1/auth/vos-token-exchange
Authorization: Bearer <VOS access token>
```

JSON body is also supported:

```json
{
  "access_token": "<VOS access token>"
}
```

Recommended flow:

1. The user opens another app inside VOS.
2. That app obtains the current user's VOS access token from the VOS session or official VOS SDK.
3. That app forwards the VOS token to HybRAG `/api/v1/auth/vos-token-exchange`.
4. HybRAG verifies the token through VOS `/v1000/oauth2/userinfo`, or legacy `/v1000/user/check` on older VOS installations.
5. HybRAG maps the VOS username to `${username}@local` and creates the user plus personal workspace on first access.
6. The caller then uses the returned HybRAG `token` for HybRAG API requests.

Identity mapping is stable across VOS apps:

| VOS user | HybRAG account | Default workspace |
| --- | --- | --- |
| `admin` | `admin@local` | `admin's Workspace` |
| `alice` | `alice@local` | `alice's Workspace` |

HybRAG's VOS package declares `oauth2.client.id=com.ictrek.hybrag`, `scope=openid profile email`, PKCE S256, and `token_endpoint_auth_method=none`. Before VOS Fastpath is available, frontend-only apps may follow HybRAG's legacy probing order: `window.__VOS_APP_CONTEXT__.accessToken`, `window.__VOS_APP_CONTEXT__.token`, `window.__VOS_ACCESS_TOKEN__`, then same-origin `localStorage` stores ending with `-core-access`. The localStorage/secure-ls path is a transition layer only. New apps should prefer `window.vos_platform.api.v1000.oauth2`.

HybRAG is currently packaged as a VOS-only app. The frontend no longer shows the normal login/register entry; it keeps waiting and retrying VOS automatic login until both VOS user identity and the HybRAG backend are ready. If it stays on the waiting page, check whether the app container listens on `8080`, PGV is reachable, and backend initialization logs have completed.

`X-External-User-ID` is not a keyless login mechanism. It only works together with a valid HybRAG API Key for trusted server-side integrations that need end-user session isolation.

## Default Models

The app container entrypoint generates four YAML-managed model rows at runtime:

| Type | display_name | endpoint | Default model |
| --- | --- | --- | --- |
| KnowledgeQA | `Model Hub Ollama QA (model-hub-ollama-qa)` | `http://model-hub-ollama-qa:11434/v1` | `qwen3.5:2b` |
| VLLM | `Model Hub Ollama VLM (model-hub-ollama-qa)` | `http://model-hub-ollama-qa:11434/v1` | `qwen3.5:2b` |
| Embedding | `Model Hub Ollama Embedding (model-hub-ollama-embedding)` | `http://model-hub-ollama-embedding:11434/v1` | `bge-m3` |
| ReRank | `Model Hub Ollama ReRank (model-hub-ollama-rerank)` | `http://model-hub-ollama-rerank:11434/v1` | `qllama/bge-reranker-v2-m3:q8_0` |

The default model names are fixed to `qwen3.5:2b`, `bge-m3`, and `qllama/bge-reranker-v2-m3:q8_0` in the HybRAG package. ReRank is added only to the default model list; it is not automatically assigned to knowledge base `rerank_model_id`. Model download, prewarm, context size, and Ollama concurrency are configured in Model Hub, not in the HybRAG install form.

QA, VLM, and embedding use the native Ollama `11434/v1` endpoint; reranking uses ictrek Ollama's standard `11434/v1/rerank` endpoint with the generic provider and probability scores, without an embedding adapter. Downloads and progress use the Model Hub management API. Default QA and VLM models use `thinking_control=reasoning_effort`: explicit off sends `reasoning_effort:"none"`; unspecified requests, including OCR, retain the backend default.

Model Hub manages model storage, download tasks, and Ollama concurrency. When HybRAG opens, it requests missing default models through Model Hub and displays task progress. The rerank worker provides two slots by default.

## Troubleshooting

For detailed instructions on prewarming, keeping models loaded, and troubleshooting, see `ictrek.app/docs/vos-ollama-prewarm.md` in the repository.
# Legacy model service compatibility

The default `HYBRAG_MODEL_BACKEND=auto` independently adds available V-Scheduler and legacy Model Hub models; both may coexist without replacing user cloud models or defaults. Cloud-only operation requires neither local model service. PGV is the only required dependency.

V-Scheduler uses the independent `http://v-scheduler:8080/v1` origin. Legacy models are discovered through the published legacy V-Router service name, optionally overridden with `HYBRAG_LEGACY_V_ROUTER_URL` and its dedicated `HYBRAG_LEGACY_V_ROUTER_API_KEY`. Credentials never cross gateway origins. Automatic mode does not wait for optional local services before resuming cloud-model tasks.

HybRAG uses the same gateway and service authentication after V-Scheduler splits its node backend and combines its Ollama containers. Use the full model ID returned by the gateway when choosing a model for a knowledge base, such as `ollama-node-<node-id>-embedding/bge-m3:latest`. Existing model IDs, URLs, and API keys remain valid.

Existing Model Hub / V-Router services remain supported through `HYBRAG_MODEL_BACKEND=model-hub`, but are not installation dependencies: an older installed legacy service must not block an upgrade using V-Scheduler. Verify those services are available before selecting legacy mode.

On VOS with Traefik v3, opening the app root directly in a browser redirects to its VOS page. Embedded pages and API requests use their existing routes.

## Cross-node compute nodes

Install the full HybRAG app on both VOS nodes. On the provider, open **System settings → Compute nodes**, enable sharing, generate a one-time access code, and optionally enable **Document processing** (PDF parsing/OCR/image captioning) and **Text inference** (sharing local chat models for remote document summary and auto question generation). On the consumer, add the node or click **Check** to discover authorized capabilities and models, then select per-knowledge-base compute targets for summary and auto question generation. Processing Trace displays execution nodes, measured durations, and failure reasons.


## Smart Archive

Administrators can enable Smart Archive under Settings → Integrations. Upgrades retain files, records and the previous setting. Configure folder access before importing. See Smart Archive and API in the in-app API documentation.
