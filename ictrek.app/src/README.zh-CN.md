# HybRAG

新安装使用 `amd-cpu` 或 `arm-cpu`。为兼容 0.1.88 及更早版本的已安装实例，本包同时保留旧 `amd`/`arm` profile；旧实例可以直接升级，升级时保留应用存储。回退时选择旧版本对应选项。应用 API 保持一致。

HybRAG 是企业知识库、RAG 问答、Wiki 知识图谱和智能体平台。本 VOS 包使用 pull 模式安装 HybRAG 运行组件，默认复用 Model Hub 已预热并常驻的 QA、图片理解和 embedding 后端。为避免额外构建和飞书列迁移，镜像仓库名仍沿用已发布的 `weknora*` 镜像；VOS 应用名、app id、路由和容器服务名使用 HybRAG。

## 组件

- HybRAG Web 前端
- HybRAG App API
- DocReader 文档解析服务
- Agent Skills sandbox 镜像
- Redis
- Neo4j 知识图谱数据库
- 外部 PGV/Postgres 依赖

## Profile

安装时只需要选择一个 profile：新安装使用 `amd-cpu` 或 `arm-cpu`；`amd`/`arm` 仅用于兼容 0.1.88 及更早版本的升级。HybRAG 自身不启动 Ollama，可选的 V-Scheduler 或 Model Hub 负责本地模型运行时差异，因此 HybRAG 包只保留 AMD64 和 ARM64 两种硬件方向。

## 安装配置

PGV 是唯一必需安装依赖，最低版本在打包时从最新正式发布解析。V-Scheduler 和 Model Hub 均为可选服务，存在时分别自动添加可用模型，也可仅添加云模型使用。

已实现（安装模板）：Application Config（安装参数）中的“文档生成语言”对应 `WEKNORA_LANGUAGE`，类型为 `string`，默认留空。留空时跟随 `Accept-Language`（请求中的语言偏好），未提供该请求头时回退到 `zh-CN`；填写 `zh-CN`、`en-US` 等值可指定文档摘要和问题生成的语言。非空值也会覆盖内置智能体名称和描述的请求语言。修改配置并重建后端容器后对新任务生效，已生成内容不会自动改变。

安装 UI 不再要求选择 HybRAG 私有数据路径。VOS 自动分配 `VOS_APP_STORAGE_PATH`，运行数据分别写入其 `files`、`docreader`、`redis`、`neo4j` 子目录；本地模型由对应的 V-Scheduler 或 Model Hub 管理。Docker sandbox 固定挂载宿主机 `/var/run/docker.sock`，不允许在安装表单中改写。

Postgres 通过 PGV 提供，默认连接 `shared-pgv:5432`，用户/密码/数据库为 `weknora` / `weknora` / `WeKnora`。这些字段也会在安装 UI 中暴露；如果 PGV 安装时改过用户名、密码或数据库名，需要在 HybRAG 安装表单里同步修改。

实体关系知识图谱默认开启。VOS 包会随 HybRAG 启动独立 `hybrag-neo4j` 服务，App 内部默认使用 `bolt://hybrag-neo4j:7687` 连接，默认用户名/密码为 `neo4j` / `hybrag-neo4j`。Neo4j 数据写入 `${VOS_APP_STORAGE_PATH}/neo4j`，宿主机调试端口默认避开官方端口，使用 `27474`(Browser) 和 `27687`(Bolt)。如果要接入外部 Neo4j，可在安装 UI 中关闭内置服务使用方式对应的默认值，并同步修改 `NEO4J_URI`、`NEO4J_USERNAME`、`NEO4J_PASSWORD`。

## VOS 免登录

当前包优先使用 VOS OIDC Fastpath 免登录。VOS 1.1+ 会向同域 iframe 注入 `window.vos_platform`，HybRAG 前端通过 `oauth2.authorize()` 和 `oauth2.token()` 获取应用 access token，后端再调用 `HYBRAG_VOS_OIDC_USERINFO_URL` 指向的 `/v1000/oauth2/userinfo` 校验 token。旧的 `window.__VOS_APP_CONTEXT__` / 同源会话 token 读取和 `/v1000/user/check` 校验仅作为老 VOS 版本降级路径保留。

校验成功后，HybRAG 会按 VOS 用户名自动创建或登录 `username@local` 账户，并创建对应个人空间。`admin` 用户映射为 `admin@local`，会自动提升为 HybRAG 系统管理员并拥有跨空间管理权限。

`manifest.yml` 已声明 `oauth2.client.id=com.ictrek.hybrag`、`scope=openid profile email`、PKCE S256 和 public client 模式。只要 VOS 安装时成功注册该 client，HybRAG 会自动使用标准 Fastpath；`HYBRAG_VOS_SSO_ENABLED=false` 可关闭 VOS 免登录。

当前 HybRAG 只按 VOS app 使用，前端不会再展示普通登录/注册入口。打开应用时如果后端、PGV 或 Model Hub 尚未就绪，页面会保持 VOS 自动登录等待状态并重试；长时间停留时先检查 app 容器是否监听 `8080`、PGV 是否可连接、以及后端日志中的容器初始化步骤。

## 其他 VOS App 接入 HybRAG 用户身份

其他 VOS app 如果要以当前 VOS 用户身份访问 HybRAG，不要共享或硬编码 HybRAG 工作区级 API Key。VOS 1.1+ 同域 iframe app 推荐先走自身 `oauth2.client` 的 Fastpath，拿到 VOS OIDC 应用 access token 后可以直接调用 HybRAG 业务 API：

```http
POST /api/v1/knowledge-chat/{session_id}
Authorization: Bearer <VOS OIDC app access token>
```

HybRAG 会校验 VOS token，并按该 VOS 用户映射出的 HybRAG 用户权限执行。也可以先把 VOS token 换成 HybRAG token：

```http
POST /api/v1/auth/vos-oidc
Authorization: Bearer <VOS OIDC app access token>
```

老 VOS 版本可继续调用 HybRAG 的 VOS token exchange：

```http
POST /api/v1/auth/vos-token-exchange
Authorization: Bearer <VOS access token>
```

也可以用 JSON body：

```json
{
  "access_token": "<VOS access token>"
}
```

推荐流程：

1. 用户在 VOS 中打开其他 app。
2. 该 app 从 VOS 当前会话或 VOS 官方 SDK 取得当前用户的 VOS access token。
3. 该 app 后端把这个 token 转发给 HybRAG `/api/v1/auth/vos-token-exchange`。
4. HybRAG 调 VOS `/v1000/oauth2/userinfo` 或旧 `/v1000/user/check` 校验 token。
5. HybRAG 按 VOS 用户名映射到 `${username}@local`，首次访问时自动创建用户和个人空间。
6. 该 app 后续调用 HybRAG API 时使用 exchange 返回的 HybRAG `token`。

账户统一规则：

| VOS 用户 | HybRAG 账户 | 默认空间 |
| --- | --- | --- |
| `admin` | `admin@local` | `admin's Workspace` |
| `alice` | `alice@local` | `alice's Workspace` |

只有当前 VOS 没有 Fastpath 时，前端临时适配才按 HybRAG 的旧顺序取 token：先读 `window.__VOS_APP_CONTEXT__.accessToken`，再读 `window.__VOS_APP_CONTEXT__.token`，再读 `window.__VOS_ACCESS_TOKEN__`，最后兼容同源 `localStorage` 中以 `-core-access` 结尾的 VOS store。这个 localStorage/secure-ls 方案只是过渡方案；新的 VOS app 应优先使用 `window.vos_platform.api.v1000.oauth2`。

`X-External-User-ID` 不是免 key 登录机制。它只适用于已经带 HybRAG API Key 的可信服务端调用，用来隔离终端用户会话；不负责校验 VOS 用户身份。

## 模型

本包不在 VOS 包里放额外 `config/` 目录。App 容器启动脚本会在运行时生成 `builtin_models.yaml` 并自动创建四条 YAML 托管模型行。界面中可通过 display name 区分三个 Model Hub Ollama 后端：

- `Model Hub Ollama QA (model-hub-ollama-qa)`：KnowledgeQA，端点 `http://model-hub-ollama-qa:11434/v1`
- `Model Hub Ollama VLM (model-hub-ollama-qa)`：VLLM，端点 `http://model-hub-ollama-qa:11434/v1`
- `Model Hub Ollama Embedding (model-hub-ollama-embedding)`：Embedding，端点 `http://model-hub-ollama-embedding:11434/v1`
- `Model Hub Ollama ReRank (model-hub-ollama-rerank)`：ReRank，端点 `http://model-hub-ollama-rerank:11434/v1`

QA、VLM 和 embedding 模型行使用 Ollama 原生 `11434/v1`；ReRank 使用 ictrek Ollama 的通用 `11434/v1/rerank` 接口（generic provider、probability 分数）；不再调用 `/api/embed` 评分。模型下载及进度由 Model Hub 的管理 API 提供。

默认模型名固定为 `qwen3.5:2b`、`bge-m3` 和 `qllama/bge-reranker-v2-m3:q8_0`，不再作为 HybRAG 安装参数暴露。ReRank 只进入默认模型列表，不会自动绑定到知识库 `rerank_model_id`。模型下载、预热、上下文和并发由 Model Hub 配置；运行后也可以在 HybRAG UI 中添加或修改其他模型。

默认 QA、VLM 使用 `thinking_control=reasoning_effort`，显式关闭思考时向 Ollama 原生 `11434/v1` 发送 `reasoning_effort:"none"`；未指定偏好时保留后端默认值，OCR 调用也遵循此规则。vLLM / generic Qwen3.5 关闭思考使用 `thinking_control=chat_template_kwargs`，请求会发送 `chat_template_kwargs.enable_thinking=false`。

启动时，HybRAG 会等待 Model Hub 两个 Ollama 的 `/v1/models` 可访问后再触发失败文档补交。打开页面会检查默认模型，缺失时通过 Model Hub 发起下载并显示进度。默认按 QA 总槽位 `8`、聊天预留 `2`、后台共享 `6` 调度；embedding 后台使用 `2`；ReRank worker 按 Model Hub 配置提供 `2` 个槽位。

详细预热、常驻和排错说明见仓库文档 `ictrek.app/docs/vos-ollama-prewarm.md`。
# 旧模型服务兼容

默认 `HYBRAG_MODEL_BACKEND=auto` 会独立添加 V-Scheduler 与旧 Model Hub 的可用模型，两者可以同时显示；不会替换用户的云模型或默认模型。未安装任何本地模型服务时仍可使用自建云模型，PGV 是唯一必需依赖。

V-Scheduler 使用独立 `http://v-scheduler:8080/v1`。旧 Model Hub 经实际发布的旧 V-Router 独立服务名自动发现，也可设置 `HYBRAG_LEGACY_V_ROUTER_URL` 与其专用 `HYBRAG_LEGACY_V_ROUTER_API_KEY`；两套网关密钥不混用。自动模式不等待可选本地服务才处理云模型的恢复任务。

V-Scheduler 拆分节点后端并合并 Ollama 容器后，HybRAG 仍用原网关和服务鉴权。配置知识库模型时，可使用网关返回的完整模型 ID，例如分节点向量模型 `ollama-node-<node-id>-embedding/bge-m3:latest`。已保存的模型 ID、URL 和 API Key 可以继续使用。

旧 Model Hub / V-Router 可继续由 `HYBRAG_MODEL_BACKEND=model-hub` 使用，但不再作为安装依赖声明，避免已安装的旧服务版本阻止 V-Scheduler 模式升级。使用旧模式前请自行确认对应服务可用。

在使用 Traefik v3 的 VOS 上，从浏览器直接打开应用根地址会跳转到 VOS 应用页面。嵌入页面和 API 请求沿用原有路由。

## 跨节点算力节点

两台 VOS 节点完整安装 HybRAG。提供方管理员在「系统设置 → 算力节点」开启共享并生成一次性接入码，并可按需开放「文档处理」（解析/OCR/图片描述）与「文本推理」（开放本地对话模型供远端摘要与自动问题生成使用）。使用方粘贴接入码添加节点或对已有节点点击「检查」发现授权能力，在知识库设置中逐库选择摘要与问题生成算力节点，Trace 展示各步执行节点、耗时与失败原因。


## 智能档案

管理员可在“设置 → 发布集成 → 智能档案”独立启用档案管理。升级保留原文、记录和旧开关状态。请在上传前配置文件夹权限。操作方法和接口见应用内 API 文档“智能档案与接口”。
