# 智能档案与接口

## 开始使用

管理员在“设置 → 发布集成 → 智能档案”启用。升级时一次性继承原法律工作台开关，原资料在默认文件夹，之后两者独立。新工作区默认关闭。停用保留原文和记录，暂停访问与提醒投递。

从左侧“智能档案”进入工作概览。在文件夹中导入 PDF、Word、Excel、JPG、PNG、WEBP 或目录。目录导入保留层级，逐文件提交。请等待上传完成后离页。已提交的文件由后台继续处理。上传失败可单独重试，已建档的解析失败可选中后重新提取。同一目录重复内容不会重复建档，跨目录独立管理。空权限表继承父级，指定成员后只能在父级许可内继续收窄。

“档案设置”可选视觉、文本提取、问答、嵌入、重排模型。嵌入设置用于新建索引，不自动重建已有索引。上传样本或粘贴文本，生成模板草稿，核对字段、提醒提前天数和校验规则后试提取并保存。历史档案不自动切换版本。在“全部档案”选择新模板及档案后重新提取，人工修改优先。

“待复核”中点击档案查看原文证据。核对缺失字段、低置信度结果和关联，保存后单独确认提醒。确认提醒后按工作区时区 09:00 和提前天数安排通知，旧草稿仍须启用。部分归还时保留提醒，全部完成后才结束相关提醒。详情可查变更记录。助手使用所选可见档案，点击编号对应的来源核对原文。检索结果受权限限制。当前列表最多 500 条，搜索首批 100 条，超出模型证据窗口时请缩小范围。

## 工作区 API

以下相对路径以 /api/v1/archive 为前缀。VOS 在应用根路径下访问。使用当前工作区网页登录凭据，发送 JSON，文件上传用 multipart/form-data。成功返回 success=true 和 data。读取需 Viewer，内容编辑需 Contributor，设置、模板、权限、删除与恢复需 Admin。文件夹授权不能超过工作区角色。

| 方法和路径 | 请求与返回 |
| --- | --- |
| GET、PUT /access | 读取或提交 {"enabled":true}。返回生效值。停用后仍可管理开关。 |
| GET /workspace | 返回 folders、editable（可编辑目录 ID）和 templates（版本降序）。默认目录 ID 为空字符串。 |
| POST /folders、PUT /folders/:id | name、parent_id、members。members 为 JSON 字符串，将用户 ID 映射到 view 或 edit，空对象继承。更新只改名称和授权。 |
| POST /templates | name 与 definition 字符串。定义含 fields 和 states。字段含 name、kind、hint、required、pattern，可选 days 为 0 到 3650。每次保存创建新版本。 |
| POST /samples | 表单 file，返回 text，最多 18000 字符，不建档。 |
| POST /assistant | question、ids、mode。ask 须提供 1 到 500 个来源 ID。template 与 test 使用样本文本。返回 answer、ids。 |
| GET、PATCH /settings | 使用 extraction_model_id、text_model_id、assistant_model_id、embedding_model_id、rerank_model_id 配置模型。空值选择默认模型，重排可关闭。另有 timezone、trash_retention_days。 |
| POST /import-batches | 表单 files，可选查询 folder_id、template_id。202 返回批次。GET /import-batches/:id 查询进度，追加 /events 订阅事件流。 |
| GET /documents、GET /documents/:id | 可按 q、archived=true 或 trash=true 查询。返回文档列表或详情。 |
| GET /documents/:id/history | text 为解析文本，changes 为操作者、时间和变更内容。 |
| PATCH /documents/:id/metadata | 可选 tags、status、review、close、template_id、link（关联目标 ID）、reject。close 结束当前档案所有活动提醒。 |
| PATCH /documents/:id | 按字段名提交人工修正。POST /documents/:id/retry-extraction 重新提取。 |
| GET /customers、PATCH /customers/:id | 列表使用 GET /customers，更新使用 PATCH /customers/:id，roles 可填写多种身份。 |
| POST /reminder-candidates/:id/create | offset_days、time、assignee_id。确认即启用，重复确认返回相同提醒。 |
| GET /notifications | unread=true 仅查未读。POST /notifications/:id/read 标记已读。 |

请求示例（已登录的同源浏览器）

```js
await fetch('/api/v1/archive/assistant', {
  method: 'POST',
  headers: {'Content-Type':'application/json', Authorization:'Bearer <token>'},
  body: JSON.stringify({mode:'ask', ids:['<document-id>'], question:'归还日期是哪天？'})
})
```

400 检查字段、日期及状态，401 重新登录，403 检查开关与目录权限，404 刷新来源，409 检查同名目录或版本冲突，5xx 检查模型与存储配置后重试。不要对新建模板盲目重试。
