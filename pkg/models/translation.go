package models

import (
	"time"

	"github.com/google/uuid"
)

// TranslationRequest represents a translation request
type TranslationRequest struct {
	UserID         uuid.UUID  `json:"-"`
	Text           string     `json:"text" binding:"required"`
	SourceLanguage string     `json:"source_language" binding:"required"`
	TargetLanguage string     `json:"target_language" binding:"required"`
	CallSessionID  *uuid.UUID `json:"call_session_id,omitempty"`
}

// TranslationResult represents a translation result
type TranslationResult struct {
	ID              uuid.UUID `json:"id"`
	OriginalText    string    `json:"original_text"`
	TranslatedText  string    `json:"translated_text"`
	SourceLanguage  string    `json:"source_language"`
	TargetLanguage  string    `json:"target_language"`
	Confidence      float64   `json:"confidence"`
	TranslationTime time.Time `json:"translation_time"`
}

// AudioTranslationRequest represents a request to translate audio
type AudioTranslationRequest struct {
	UserID         uuid.UUID  `json:"-"`
	AudioData      []byte     `json:"audio_data" binding:"required"`
	SourceLanguage string     `json:"source_language" binding:"required"`
	TargetLanguage string     `json:"target_language" binding:"required"`
	CallSessionID  *uuid.UUID `json:"call_session_id,omitempty"`
}

// AudioTranslationResult represents an audio translation result
type AudioTranslationResult struct {
	ID              uuid.UUID `json:"id"`
	OriginalText    string    `json:"original_text"`
	TranslatedText  string    `json:"translated_text"`
	SourceLanguage  string    `json:"source_language"`
	TargetLanguage  string    `json:"target_language"`
	AudioData       []byte    `json:"audio_data"`
	TranslationTime time.Time `json:"translation_time"`
}

// TranslationResponse represents a translation response
type TranslationResponse struct {
	Text           string    `json:"text"`
	SourceLanguage string    `json:"source_language"`
	TargetLanguage string    `json:"target_language"`
	Confidence     float64   `json:"confidence"`
	Timestamp      time.Time `json:"timestamp"`
}

// STTRequest represents a speech-to-text request
type STTRequest struct {
	AudioData     []byte     `json:"audio_data" binding:"required"`
	Language      string     `json:"language" binding:"required"`
	UserID        uuid.UUID  `json:"user_id"`
	CallSessionID *uuid.UUID `json:"call_session_id,omitempty"`
	Streaming     bool       `json:"streaming,omitempty"`
}

// STTResponse represents a speech-to-text response
type STTResponse struct {
	Text       string    `json:"text"`
	Language   string    `json:"language"`
	Confidence float64   `json:"confidence"`
	IsFinal    bool      `json:"is_final"`
	Timestamp  time.Time `json:"timestamp"`
}

// TTSRequest represents a text-to-speech request
type TTSRequest struct {
	Text          string     `json:"text" binding:"required"`
	Language      string     `json:"language" binding:"required"`
	Voice         string     `json:"voice,omitempty"`
	UserID        uuid.UUID  `json:"user_id"`
	CallSessionID *uuid.UUID `json:"call_session_id,omitempty"`
}

// TTSResponse represents a text-to-speech response
type TTSResponse struct {
	AudioData []byte    `json:"audio_data"`
	Language  string    `json:"language"`
	Voice     string    `json:"voice"`
	Duration  float64   `json:"duration"`
	Timestamp time.Time `json:"timestamp"`
}

// Language represents a supported language
type Language struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	NativeName  string `json:"native_name"`
	IsSupported bool   `json:"is_supported"`
}

// GetSupportedLanguagesResponse represents supported languages
type GetSupportedLanguagesResponse struct {
	Languages []Language `json:"languages"`
}

// TranslationCache represents a cached translation
type TranslationCache struct {
	ID             uuid.UUID `json:"id" db:"id"`
	SourceText     string    `json:"source_text" db:"source_text"`
	SourceLanguage string    `json:"source_language" db:"source_language"`
	TargetLanguage string    `json:"target_language" db:"target_language"`
	TranslatedText string    `json:"translated_text" db:"translated_text"`
	Confidence     float64   `json:"confidence" db:"confidence"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
	ExpiresAt      time.Time `json:"expires_at" db:"expires_at"`
}

// TranslationStats represents translation statistics
type TranslationStats struct {
	TotalTranslations int             `json:"total_translations"`
	TotalCharacters   int             `json:"total_characters"`
	AverageConfidence float64         `json:"average_confidence"`
	MostUsedLanguages []LanguageUsage `json:"most_used_languages"`
	LastTranslated    time.Time       `json:"last_translated"`
}

// LanguageUsage represents language usage statistics
type LanguageUsage struct {
	Language string `json:"language"`
	Count    int    `json:"count"`
}

// RealTimeTranslation represents a real-time translation event
type RealTimeTranslation struct {
	ID             uuid.UUID `json:"id"`
	CallSessionID  uuid.UUID `json:"call_session_id"`
	UserID         uuid.UUID `json:"user_id"`
	OriginalText   string    `json:"original_text"`
	TranslatedText string    `json:"translated_text"`
	SourceLanguage string    `json:"source_language"`
	TargetLanguage string    `json:"target_language"`
	Confidence     float64   `json:"confidence"`
	Timestamp      time.Time `json:"timestamp"`
}

// TranslationSettings represents user translation settings
type TranslationSettings struct {
	UserID            uuid.UUID `json:"user_id" db:"user_id"`
	PreferredLanguage string    `json:"preferred_language" db:"preferred_language"`
	AutoTranslate     bool      `json:"auto_translate" db:"auto_translate"`
	TranslateIncoming bool      `json:"translate_incoming" db:"translate_incoming"`
	TranslateOutgoing bool      `json:"translate_outgoing" db:"translate_outgoing"`
	VoiceLanguage     string    `json:"voice_language" db:"voice_language"`
	VoiceGender       string    `json:"voice_gender" db:"voice_gender"`
	VoiceSpeed        float64   `json:"voice_speed" db:"voice_speed"`
	CreatedAt         time.Time `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time `json:"updated_at" db:"updated_at"`
}

// UpdateTranslationSettingsRequest represents a request to update translation settings
type UpdateTranslationSettingsRequest struct {
	PreferredLanguage *string  `json:"preferred_language,omitempty"`
	AutoTranslate     *bool    `json:"auto_translate,omitempty"`
	TranslateIncoming *bool    `json:"translate_incoming,omitempty"`
	TranslateOutgoing *bool    `json:"translate_outgoing,omitempty"`
	VoiceLanguage     *string  `json:"voice_language,omitempty"`
	VoiceGender       *string  `json:"voice_gender,omitempty"`
	VoiceSpeed        *float64 `json:"voice_speed,omitempty"`
}
