-- Create messages table (partitioned by created_at)
CREATE TABLE IF NOT EXISTS messages (
    id UUID DEFAULT gen_random_uuid(),
    conversation_id UUID REFERENCES conversations(id) ON DELETE CASCADE,
    sender_id UUID REFERENCES users(id) ON DELETE SET NULL,
    content TEXT,
    message_type VARCHAR(20) DEFAULT 'text', -- text, image, file, system
    metadata JSONB DEFAULT '{}',
    parent_id UUID, -- for replies
    is_edited BOOLEAN DEFAULT FALSE,
    is_deleted BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

-- Create partitions for current and next quarters
CREATE TABLE IF NOT EXISTS messages_2025_q1 PARTITION OF messages
    FOR VALUES FROM ('2025-01-01') TO ('2025-04-01');

CREATE TABLE IF NOT EXISTS messages_2025_q2 PARTITION OF messages
    FOR VALUES FROM ('2025-04-01') TO ('2025-07-01');

CREATE TABLE IF NOT EXISTS messages_2025_q3 PARTITION OF messages
    FOR VALUES FROM ('2025-07-01') TO ('2025-10-01');

CREATE TABLE IF NOT EXISTS messages_2025_q4 PARTITION OF messages
    FOR VALUES FROM ('2025-10-01') TO ('2026-01-01');

-- Create indexes on partitions
CREATE INDEX IF NOT EXISTS idx_messages_2025_q1_conversation ON messages_2025_q1(conversation_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_messages_2025_q1_sender ON messages_2025_q1(sender_id);
CREATE INDEX IF NOT EXISTS idx_messages_2025_q1_type ON messages_2025_q1(message_type);

CREATE INDEX IF NOT EXISTS idx_messages_2025_q2_conversation ON messages_2025_q2(conversation_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_messages_2025_q2_sender ON messages_2025_q2(sender_id);
CREATE INDEX IF NOT EXISTS idx_messages_2025_q2_type ON messages_2025_q2(message_type);

CREATE INDEX IF NOT EXISTS idx_messages_2025_q3_conversation ON messages_2025_q3(conversation_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_messages_2025_q3_sender ON messages_2025_q3(sender_id);
CREATE INDEX IF NOT EXISTS idx_messages_2025_q3_type ON messages_2025_q3(message_type);

CREATE INDEX IF NOT EXISTS idx_messages_2025_q4_conversation ON messages_2025_q4(conversation_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_messages_2025_q4_sender ON messages_2025_q4(sender_id);
CREATE INDEX IF NOT EXISTS idx_messages_2025_q4_type ON messages_2025_q4(message_type);

-- Create updated_at trigger
CREATE TRIGGER update_messages_updated_at 
    BEFORE UPDATE ON messages 
    FOR EACH ROW 
    EXECUTE FUNCTION update_updated_at_column();
