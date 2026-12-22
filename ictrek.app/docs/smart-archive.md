# 智能档案

[用户操作与 API](api/smart-archive.md) · [English](api/smart-archive.en.md) · [设计与验收条件](smart-archive-design.md)

## 数据流和一致性

导入请求先把源文件写入文件服务，再创建 `archive_import_batches`、`archive_import_items` 和 `archive_documents` 记录，最后投递 `smart_archive:document_process` 任务。Redis 模式使用 Asynq；Lite 模式使用当前 `SyncTaskExecutor`，两者都只在任务负载中传递租户、批次、文档和指纹，不传递 multipart 文件内容。

任务执行前会以租户和指纹声明领取租约；租约过期或进程重启时，启动恢复逻辑会重新投递未完成项目。非默认文件夹使用独立的任务版本命名空间。项目指纹是 `tenant_id + file_hash + extraction_version`，重复导入不会重复建档或重复计数。解析/OCR 结果写入 `document_parse_artifacts`，写入成功后档案即标记为解析完成并正常显示。

托管知识库只是独立的镜像，使用 `mirror_status`（`not_started`、`pending`、`processing`、`submitted`、`failed`）表示最终一致状态。页面将解析和镜像合并成一个用户状态：解析未完成先显示解析阶段，解析完成后显示“等待同步/同步中/同步失败”，镜像已提交则统一显示“已完成”，避免同一文档同时出现两个成功状态。镜像任务只读取已经保存的源文件和解析产物：创建镜像或重新索引都以文档 ID 幂等，临时失败只重试镜像任务，耗尽后显示“同步失败”。读设置、读文档等接口不会扫描档案、回填产物或创建镜像；服务重启只恢复 `pending/processing` 镜像。删除中的文档会让并发镜像任务安全退出。

默认目录沿用原托管库，其他文件夹分别使用独立托管库。智能档案托管知识库由系统维护，描述带有 `[weknora-managed-smart-archive]` 标记。知识库详情页允许只读查看镜像文档，但不提供上传、编辑、重解析、移动或删除；这些操作必须通过智能档案页面完成。普通知识库接口拒绝直接编辑或删除该知识库；导入、恢复、重试和清理通过智能档案服务的内部写路径执行。源文件通过资源目录绑定，只有最后一个引用释放后才删除。

内部写路径会先校验当前租户、受管知识库和档案镜像元数据，再生成仅绑定到该受管知识库的任务级写授权。删除镜像时因此可以通过知识库服务的统一权限校验，同时不会获得其他知识库的写权限；API Key 的知识库范围限制仍然有效。
