# 语音转写导入与引用回听

在同一 VOS 打开 V-Voice 的「语音转写」。录音或上传文件，校对后在「导出」旁选「导入知识库」，核对目标库和可见范围，确认导入。之后可直接点显示库名的按钮，或用旁边的箭头换库。历史列表可多选后批量导入，每条独立处理。缺失原录音时，请确认文件对应后补充。录音和校对稿会独立保存到目标库，有阅读权限的成员可回听，删除 V-Voice 源记录不会删除副本。

「已可问答」表示正文已启用且索引可用。到 HybRAG 选择该库提问，打开问答中的音频引用，播放器会定位到引用开头。点原生播放键可连续听下文，点「播放片段」只听引用区间。转写列表用「引用」标记原话，播放时高亮当前语句。点语句、「上一句」「下一句」或「回到引用」可跳转并保持播放或暂停状态。滚动列表可加载更多上下文，拖动进度条可重新定位。语句以转写时间段为准，静音间隙可能没有高亮。无有效分段时仅提供整段录音。直接上传音频到 HybRAG 需要知识库配置语音识别模型，是否有精确时间取决于模型返回的分段。V-Voice 导入使用已有字幕，不重复识别。

新导入的录音在逐字时间与校对文本一致时，可按标点和停顿定位到更短的片段。无法对齐的字幕沿用原时间范围。旧文档不会自动重建，重新导入时如提示时间或内容变更，请确认后更新原文档。

连续回听是界面功能，API 和权限不变。播放器沿用「分块与标签」中的 `GET /api/v1/chunks/by-id/:id` 和 `GET /api/v1/chunks/:knowledge_id?page=1&page_size=25`，要求有原文件和所在库的读取权限。按需读取正文分块，使用 `source_locators` 中 `type=time` 的 `start_ms` 和 `end_ms`（毫秒，起点省略时为零）。上下文加载失败时可以重试，仍可操作已加载的原录音。

## 接口与权限

两款应用内的「API 文档」提供本说明。使用当前用户的 VOS 登录会话，由应用通过 VOS OAuth2 授权码和 PKCE 取得令牌，发送 Authorization: Bearer <token>。以下为同域 VOS 路由，直接服务调用去掉 /app/com.ictrek.hybrag 或 /app/com.ictrek.v-voice 前缀。不要将令牌写入 URL。导入要求目标工作空间内的文档库写权限，启用角色控制时需要库创建者或管理员权限。临时库、笔记专用库、FAQ 和 Wiki 不作为目标。

- GET /app/com.ictrek.hybrag/api/v1/knowledge-bases?voice_targets=1 返回 {"voice_targets":[{"id":"kb1","name":"会议"}]}。空列表表示无可用库。省略参数走普通列表接口，无分页或排序约定。
- POST /app/com.ictrek.hybrag/api/v1/knowledge-bases/{id}/knowledge/voice 使用 multipart/form-data。id 是上一步的库 ID。record 为当前用户的非空转写记录 ID，最多 128 字节。首次导入需提供 file（mp3、wav、m4a、flac、ogg，受 MAX_FILE_SIZE_MB 限制，默认 500 MiB）和 captions（JSON 数组字符串，最大 8 MiB，1 至 20000 项）。每项 text 为非空字幕，最多 16000 字节，start 和 end 为秒数，可带小数，缺省为 0，超过 100000000 拒绝。负起点、无效区间及从零开始的单条全文保留文字但不标记精确时间。更新时另传 expected，值为确认时收到的 version。索引失败或取消后用 record 和 retry=true 重试，无需再次上传文件，其他情况默认 retry=false。
- GET /app/com.ictrek.hybrag/api/v1/knowledge-bases/{id}/knowledge/voice/{record} 查询同一用户的导入进度。界面约每三秒复查索引中的记录。批量复用单条接口，关闭页面后已接收的任务仍可查询，传输中断的项目需重试。无独立取消接口。
- 成功返回 HTTP 200 JSON，例如 {"action":"created","id":"doc1","version":"…","status":"pending","ready":false}。id 是知识文档 ID，version 是内容版本字符串，ready 是能否用于问答。action 包括 created 新建、existing 已存在、changed 需确认更新、updated 已提交更新、busy 等待当前处理结束、audio_changed 原文件不符、retry 已重新排队。不存在时仅返回 {"action":"missing"}。同用户、同库、同记录只保留一个有效副本。不同库互不影响。
- status 包括 pending 排队、processing 处理中、finalizing 正在补充摘要等、completed 完成、failed 失败、cancelled 已取消、deleting 删除中。finalizing 和 completed 在文档启用时可问答。失败可单独重试，权限或配额问题应先处理。400 检查字段和格式，401 重新登录，403 检查权限，404 检查应用版本和目标，413 缩小上传，服务错误或超时先查询再重试。
- V-Voice 内部传输使用 GET /app/com.ictrek.v-voice/studio-api/import-scope 返回 {"scope":"当前用户的隔离标识"}。POST /app/com.ictrek.v-voice/studio-api/transcript-media?id={record}&ext=.wav&restore=1 请求体为原始媒体字节，最大 500 MiB。ext 为带点扩展名，restore=1 表示补录并核对可用时长，首次保存省略或填 0。视频只保存音轨。成功返回当前转写记录，含 id、name、fileName、audioFile、duration（秒）、language、excerpt、createdAt 和可选 updatedAt、videoFile，空的可选字段可省略。404 找不到本人记录，409 已关联或记录变化，422 媒体无效或时长不匹配，507 存储不足。

## 示例

```sh
curl -H "Authorization: Bearer $VOS_TOKEN" -F record=meeting1 -F file=@meeting.wav \
  -F 'captions=[{"start":12.5,"end":18,"text":"周五上线"}]' \
  "$VOS_ORIGIN/app/com.ictrek.hybrag/api/v1/knowledge-bases/$KB_ID/knowledge/voice"
```
