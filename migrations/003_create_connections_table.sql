-- Create connections table (LinkedIn-style network)
CREATE TABLE IF NOT EXISTS connections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    connected_user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    status VARCHAR(20) DEFAULT 'pending', -- pending, accepted, blocked
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(user_id, connected_user_id)
);

-- Create indexes
CREATE INDEX IF NOT EXISTS idx_connections_user ON connections(user_id, status);
CREATE INDEX IF NOT EXISTS idx_connections_connected ON connections(connected_user_id, status);
CREATE INDEX IF NOT EXISTS idx_connections_status ON connections(status);
CREATE INDEX IF NOT EXISTS idx_connections_created_at ON connections(created_at);

-- Create check constraint to prevent self-connection
ALTER TABLE connections ADD CONSTRAINT check_no_self_connection 
    CHECK (user_id != connected_user_id);
