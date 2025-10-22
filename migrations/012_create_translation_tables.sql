-- Create translation_cache table
CREATE TABLE IF NOT EXISTS translation_cache (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_text TEXT NOT NULL,
    source_language VARCHAR(10) NOT NULL,
    target_language VARCHAR(10) NOT NULL,
    translated_text TEXT NOT NULL,
    confidence FLOAT DEFAULT 0.0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL
);

-- Create indexes
CREATE INDEX IF NOT EXISTS idx_translation_cache_languages ON translation_cache(source_language, target_language);
CREATE INDEX IF NOT EXISTS idx_translation_cache_expires_at ON translation_cache(expires_at);
CREATE INDEX IF NOT EXISTS idx_translation_cache_created_at ON translation_cache(created_at);

-- Create translation_settings table
CREATE TABLE IF NOT EXISTS translation_settings (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    preferred_language VARCHAR(10) DEFAULT 'en',
    auto_translate BOOLEAN DEFAULT FALSE,
    translate_incoming BOOLEAN DEFAULT TRUE,
    translate_outgoing BOOLEAN DEFAULT TRUE,
    voice_language VARCHAR(10) DEFAULT 'en',
    voice_gender VARCHAR(10) DEFAULT 'neutral',
    voice_speed FLOAT DEFAULT 1.0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Create updated_at trigger
CREATE TRIGGER update_translation_settings_updated_at 
    BEFORE UPDATE ON translation_settings 
    FOR EACH ROW 
    EXECUTE FUNCTION update_updated_at_column();
