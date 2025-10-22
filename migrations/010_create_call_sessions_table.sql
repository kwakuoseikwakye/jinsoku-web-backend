-- Create call_sessions table
CREATE TABLE IF NOT EXISTS call_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID REFERENCES conversations(id),
    type VARCHAR(20) NOT NULL, -- audio, video
    status VARCHAR(20) DEFAULT 'active', -- active, ended
    started_at TIMESTAMPTZ DEFAULT NOW(),
    ended_at TIMESTAMPTZ,
    recording_url TEXT
);

-- Create indexes
CREATE INDEX IF NOT EXISTS idx_call_sessions_conversation ON call_sessions(conversation_id);
CREATE INDEX IF NOT EXISTS idx_call_sessions_type ON call_sessions(type);
CREATE INDEX IF NOT EXISTS idx_call_sessions_status ON call_sessions(status);
CREATE INDEX IF NOT EXISTS idx_call_sessions_started_at ON call_sessions(started_at);
