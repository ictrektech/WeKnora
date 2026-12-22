ALTER TABLE tenants ADD COLUMN archive_enabled BOOLEAN;
ALTER TABLE archive_documents ADD COLUMN folder_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE archive_documents ADD COLUMN template_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE archive_documents ADD COLUMN business_status TEXT NOT NULL DEFAULT '';
ALTER TABLE archive_documents ADD COLUMN tags TEXT NOT NULL DEFAULT '';
ALTER TABLE archive_documents ADD COLUMN manual_fields TEXT NOT NULL DEFAULT '{}';
ALTER TABLE archive_settings ADD COLUMN text_model_id TEXT NOT NULL DEFAULT '';
ALTER TABLE archive_settings ADD COLUMN assistant_model_id TEXT NOT NULL DEFAULT '';
ALTER TABLE archive_settings ADD COLUMN embedding_model_id TEXT NOT NULL DEFAULT '';
ALTER TABLE archive_settings ADD COLUMN rerank_model_id TEXT NOT NULL DEFAULT '';
CREATE TABLE archive_folders (
 id VARCHAR(36) PRIMARY KEY, tenant_id BIGINT NOT NULL, name TEXT NOT NULL,
 parent_id VARCHAR(36) NOT NULL DEFAULT '', members TEXT NOT NULL DEFAULT '{}',
 created_by VARCHAR(128) NOT NULL, UNIQUE(tenant_id,parent_id,name)
);
CREATE INDEX idx_archive_folder_docs ON archive_documents(tenant_id,folder_id,updated_at);
CREATE TABLE archive_templates (
 id VARCHAR(36) PRIMARY KEY, tenant_id BIGINT NOT NULL, name TEXT NOT NULL,
 version INTEGER NOT NULL, definition TEXT NOT NULL, UNIQUE(tenant_id,name,version)
);
CREATE TABLE archive_changes (
 id VARCHAR(36) PRIMARY KEY, tenant_id BIGINT NOT NULL, document_id VARCHAR(36) NOT NULL REFERENCES archive_documents(id) ON DELETE CASCADE,
 actor TEXT NOT NULL, detail TEXT NOT NULL, created_at TIMESTAMP NOT NULL
);
CREATE INDEX idx_archive_changes_document ON archive_changes(tenant_id,document_id,created_at);
ALTER TABLE archive_customers ADD COLUMN roles TEXT NOT NULL DEFAULT '';
