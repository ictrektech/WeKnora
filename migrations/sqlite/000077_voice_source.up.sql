CREATE UNIQUE INDEX IF NOT EXISTS uq_voice_source ON knowledges (tenant_id, knowledge_base_id, source) WHERE channel = 'v-voice' AND source LIKE 'voice:%' AND deleted_at IS NULL;
