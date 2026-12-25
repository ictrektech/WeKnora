# 模型引用与批量替换

在「设置 → 模型管理」点击模型卡片的「… → 查看引用 / 批量替换」。删除受阻时也会显示引用。空间管理员或所有者可以选择一个已启用的同类型模型，默认选中所有可操作资源。取消勾选可保留个别配置。「仅替换」保留原模型。「替换并删除」需要全选并再次确认，事务内复查引用，失败则回滚。替换只影响后续调用，不重新生成已有摘要、文档或索引，不修改空间默认配置。单项调整可用「打开配置」。

个人模型仅本人可管理，共享模型不能换成个人模型。内置模型不可删除。视觉引用要求视觉能力，向量模型需要单独迁移索引。私有和智能归档托管知识库计入总数但不列出，仍会阻止删除。如果没有候选模型，先添加或启用兼容模型。接口见「设置 → API 文档 → 模型引用与批量替换」。

## HTTP API

在「设置 → API 集成」查看安装地址。下例为 VOS，直连开放时默认 http://<HOST>:29081/api/v1。使用当前空间管理员或所有者的 Bearer 令牌。API 密钥还须满足模型管理路由的完全访问和 manage_models 权限要求。以下路径均相对 API 根地址，id 为必填原模型 ID 字符串，无查询参数，收发 JSON。

### GET /models/{id}

查看模型详情无需等待下载完成。HTTP 200 的 data.status 可能为 active、downloading、download_failed 或 unavailable。只有 local 来源需要下载。远程配置出现下载状态时，卡片显示「状态异常」。模型可见不代表推理可用。

### DELETE /models/{id}

在模型卡片点击删除并确认。个人模型由本人删除，共享模型由空间管理员或所有者删除。内置模型受保护。无需请求体。未就绪或下载失败也能删除。成功返回 HTTP 200 和 {"success":true,"message":"Model deleted"}。删除成功后取消当前应用进程内该配置的下载请求，保留 Ollama 共享权重。仍有引用时返回 400/2300，原下载继续。此时可根据下方接口选择替代模型。

### GET /models/{id}/usages

无请求体，不分页。data.knowledge_bases 和 agents 是资源数组，元素含字符串 id、name 和按顺序列出用途的字符串数组 bindings。knowledge_base_total 和 agent_total 为整数总数。long_term_memory.bindings 表示空间长期记忆。空列表为 []。

### POST /models/{id}/replace

必填 target_id（不同的目标模型 ID 字符串）及 selected（从上述 data 保留选中项，至少一项）。每项需保留 id 和完整有序 bindings。name 和总数不参与更新，可省略。未选分组可省略。delete_source 布尔值默认 false，true 表示替换后删除。结果同步返回。
- 知识库用途为 summary_model、question_model、wiki_synthesis_model、auto_tag_model、image_processing_model、vlm_model、asr_model、embedding_model。智能体用途为 chat_model、query_understand_model、follow_up_model、rerank_model、vlm_model、asr_model。长期记忆用途为 extract_model、embedding_model。embedding_model 只读。

错误的 error.message 为说明，details 可为空。400/1000 检查参数、能力及内置模型限制，401/1001 重新认证，403/1002 核对权限，404/1003 核对模型可见性，409/1005 重新查询引用并确认选择，500/1007 检查服务日志。原 DELETE /models/{id} 仍以 400/2300 拦截引用，详情每组最多 50 条。超时后先重新查询，避免直接重发写请求。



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
