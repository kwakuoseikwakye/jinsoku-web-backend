package translation

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/database"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/pubsub"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Service handles translation operations
type Service struct {
	db     *database.Pool
	cache  *cache.Client
	pubsub *pubsub.Client
	logger *logrus.Logger
	config *Config
}

// Config holds translation service configuration
type Config struct {
	DeepgramAPIKey     string
	DeepgramAPIURL     string
	GoogleAPIKey       string
	GoogleTranslateURL string
	ElevenLabsAPIKey   string
	ElevenLabsAPIURL   string
	CacheTTL           time.Duration
}

// NewService creates a new translation service
func NewService(db *database.Pool, cache *cache.Client, pubsub *pubsub.Client, logger *logrus.Logger, config *Config) *Service {
	return &Service{
		db:     db,
		cache:  cache,
		pubsub: pubsub,
		logger: logger,
		config: config,
	}
}

// TranslateText translates text from source to target language
func (s *Service) TranslateText(ctx context.Context, req *models.TranslationRequest) (*models.TranslationResult, error) {
	// Check cache first
	cacheKey := fmt.Sprintf("translation:%s:%s:%s", req.SourceLanguage, req.TargetLanguage, req.Text)
	var cachedResult models.TranslationResult
	err := s.cache.GetJSON(ctx, cacheKey, &cachedResult)
	if err == nil {
		return &cachedResult, nil
	}

	// Translate using Google Translate API
	translatedText, err := s.translateWithGoogle(ctx, req.Text, req.SourceLanguage, req.TargetLanguage)
	if err != nil {
		return nil, fmt.Errorf("failed to translate text: %w", err)
	}

	result := &models.TranslationResult{
		ID:              uuid.New(),
		OriginalText:    req.Text,
		TranslatedText:  translatedText,
		SourceLanguage:  req.SourceLanguage,
		TargetLanguage:  req.TargetLanguage,
		Confidence:      0.95, // Google Translate confidence
		TranslationTime: time.Now(),
	}

	// Cache the result
	s.cache.SetJSON(ctx, cacheKey, result, s.config.CacheTTL)

	// Store translation in database
	s.storeTranslation(ctx, result)

	// Publish translation event
	s.publishTranslationEvent(ctx, result, "text_translated")

	return result, nil
}

// TranslateAudio translates audio from source to target language
func (s *Service) TranslateAudio(ctx context.Context, req *models.AudioTranslationRequest) (*models.AudioTranslationResult, error) {
	// Step 1: Speech-to-Text using Deepgram
	transcript, err := s.speechToText(ctx, req.AudioData, req.SourceLanguage)
	if err != nil {
		return nil, fmt.Errorf("failed to transcribe audio: %w", err)
	}

	// Step 2: Translate text
	translationReq := &models.TranslationRequest{
		Text:           transcript,
		SourceLanguage: req.SourceLanguage,
		TargetLanguage: req.TargetLanguage,
	}

	translationResult, err := s.TranslateText(ctx, translationReq)
	if err != nil {
		return nil, fmt.Errorf("failed to translate text: %w", err)
	}

	// Step 3: Text-to-Speech using Eleven Labs
	audioData, err := s.textToSpeech(ctx, translationResult.TranslatedText, req.TargetLanguage)
	if err != nil {
		return nil, fmt.Errorf("failed to synthesize speech: %w", err)
	}

	result := &models.AudioTranslationResult{
		ID:              uuid.New(),
		OriginalText:    transcript,
		TranslatedText:  translationResult.TranslatedText,
		SourceLanguage:  req.SourceLanguage,
		TargetLanguage:  req.TargetLanguage,
		AudioData:       audioData,
		TranslationTime: time.Now(),
	}

	// Publish audio translation event
	s.publishAudioTranslationEvent(ctx, result, "audio_translated")

	return result, nil
}

// GetSupportedLanguages returns supported languages
func (s *Service) GetSupportedLanguages(ctx context.Context) ([]*models.Language, error) {
	// Check cache first
	cacheKey := "supported_languages"
	var languages []*models.Language
	err := s.cache.GetJSON(ctx, cacheKey, &languages)
	if err == nil {
		return languages, nil
	}

	// Get supported languages from Google Translate
	languages, err = s.getGoogleSupportedLanguages(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get supported languages: %w", err)
	}

	// Cache the result
	s.cache.SetJSON(ctx, cacheKey, languages, 24*time.Hour)

	return languages, nil
}

// GetTranslationHistory gets translation history for a user
func (s *Service) GetTranslationHistory(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*models.TranslationResult, error) {
	query := `
		SELECT id, original_text, translated_text, source_language, target_language, confidence, translation_time
		FROM translated_segments 
		WHERE user_id = $1
		ORDER BY translation_time DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get translation history: %w", err)
	}
	defer rows.Close()

	var translations []*models.TranslationResult
	for rows.Next() {
		var translation models.TranslationResult
		err := rows.Scan(
			&translation.ID, &translation.OriginalText, &translation.TranslatedText,
			&translation.SourceLanguage, &translation.TargetLanguage, &translation.Confidence,
			&translation.TranslationTime,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan translation: %w", err)
		}
		translations = append(translations, &translation)
	}

	return translations, nil
}

// SetUserLanguagePreference sets user's preferred language
func (s *Service) SetUserLanguagePreference(ctx context.Context, userID uuid.UUID, language string) error {
	query := `
		INSERT INTO language_preferences (user_id, preferred_language, created_at, updated_at)
		VALUES ($1, $2, NOW(), NOW())
		ON CONFLICT (user_id) 
		DO UPDATE SET preferred_language = EXCLUDED.preferred_language, updated_at = NOW()
	`

	_, err := s.db.Exec(ctx, query, userID, language)
	if err != nil {
		return fmt.Errorf("failed to set language preference: %w", err)
	}

	// Clear user cache
	s.cache.Delete(ctx, fmt.Sprintf("user_language:%s", userID.String()))

	// Publish language preference event
	s.publishLanguagePreferenceEvent(ctx, userID, language)

	return nil
}

// GetUserLanguagePreference gets user's preferred language
func (s *Service) GetUserLanguagePreference(ctx context.Context, userID uuid.UUID) (string, error) {
	// Check cache first
	cacheKey := fmt.Sprintf("user_language:%s", userID.String())
	var language string
	err := s.cache.Get(ctx, cacheKey).Scan(&language)
	if err == nil {
		return language, nil
	}

	query := `SELECT preferred_language FROM language_preferences WHERE user_id = $1`
	err = s.db.QueryRow(ctx, query, userID).Scan(&language)
	if err != nil {
		// Return default language if not found
		return "en", nil
	}

	// Cache the result
	s.cache.Set(ctx, cacheKey, language, 1*time.Hour)

	return language, nil
}

// translateWithGoogle translates text using Google Translate API
func (s *Service) translateWithGoogle(ctx context.Context, text, sourceLang, targetLang string) (string, error) {
	url := fmt.Sprintf("%s?key=%s", s.config.GoogleTranslateURL, s.config.GoogleAPIKey)

	requestBody := map[string]interface{}{
		"q":      text,
		"source": sourceLang,
		"target": targetLang,
		"format": "text",
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("translation API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	var response struct {
		Data struct {
			Translations []struct {
				TranslatedText string `json:"translatedText"`
			} `json:"translations"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &response)
	if err != nil {
		return "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if len(response.Data.Translations) == 0 {
		return "", fmt.Errorf("no translation returned")
	}

	return response.Data.Translations[0].TranslatedText, nil
}

// speechToText converts audio to text using Deepgram
func (s *Service) speechToText(ctx context.Context, audioData []byte, language string) (string, error) {
	url := fmt.Sprintf("%s/v1/listen?model=nova-2&language=%s", s.config.DeepgramAPIURL, language)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(audioData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Token "+s.config.DeepgramAPIKey)
	req.Header.Set("Content-Type", "audio/wav")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("STT API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	var response struct {
		Results struct {
			Channels []struct {
				Alternatives []struct {
					Transcript string `json:"transcript"`
				} `json:"alternatives"`
			} `json:"channels"`
		} `json:"results"`
	}

	err = json.Unmarshal(body, &response)
	if err != nil {
		return "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if len(response.Results.Channels) == 0 || len(response.Results.Channels[0].Alternatives) == 0 {
		return "", fmt.Errorf("no transcript returned")
	}

	return response.Results.Channels[0].Alternatives[0].Transcript, nil
}

// textToSpeech converts text to speech using Eleven Labs
func (s *Service) textToSpeech(ctx context.Context, text, language string) ([]byte, error) {
	// Map language to voice ID (simplified mapping)
	voiceID := s.getVoiceIDForLanguage(language)

	url := fmt.Sprintf("%s/v1/text-to-speech/%s", s.config.ElevenLabsAPIURL, voiceID)

	requestBody := map[string]interface{}{
		"text":     text,
		"model_id": "eleven_multilingual_v2",
		"voice_settings": map[string]interface{}{
			"stability":        0.5,
			"similarity_boost": 0.5,
		},
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Accept", "audio/mpeg")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("xi-api-key", s.config.ElevenLabsAPIKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("TTS API returned status %d", resp.StatusCode)
	}

	audioData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return audioData, nil
}

// getGoogleSupportedLanguages gets supported languages from Google Translate
func (s *Service) getGoogleSupportedLanguages(ctx context.Context) ([]*models.Language, error) {
	url := fmt.Sprintf("%s/languages?key=%s", s.config.GoogleTranslateURL, s.config.GoogleAPIKey)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("languages API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var response struct {
		Data struct {
			Languages []struct {
				Language string `json:"language"`
				Name     string `json:"name"`
			} `json:"languages"`
		} `json:"data"`
	}

	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	var languages []*models.Language
	for _, lang := range response.Data.Languages {
		languages = append(languages, &models.Language{
			Code: lang.Language,
			Name: lang.Name,
		})
	}

	return languages, nil
}

// getVoiceIDForLanguage maps language to Eleven Labs voice ID
func (s *Service) getVoiceIDForLanguage(language string) string {
	voiceMap := map[string]string{
		"en": "21m00Tcm4TlvDq8ikWAM", // English
		"es": "AZnzlk1XvdvUeBnXmlld", // Spanish
		"fr": "EXAVITQu4vr4xnSDxMaL", // French
		"de": "ErXwobaYiN019PkySvjV", // German
		"it": "AZnzlk1XvdvUeBnXmlld", // Italian
		"pt": "AZnzlk1XvdvUeBnXmlld", // Portuguese
		"ru": "AZnzlk1XvdvUeBnXmlld", // Russian
		"ja": "AZnzlk1XvdvUeBnXmlld", // Japanese
		"ko": "AZnzlk1XvdvUeBnXmlld", // Korean
		"zh": "AZnzlk1XvdvUeBnXmlld", // Chinese
	}

	if voiceID, exists := voiceMap[language]; exists {
		return voiceID
	}

	// Default to English voice
	return "21m00Tcm4TlvDq8ikWAM"
}

// storeTranslation stores translation in database
func (s *Service) storeTranslation(ctx context.Context, result *models.TranslationResult) {
	query := `
		INSERT INTO translated_segments (id, user_id, original_text, translated_text, source_language, target_language, confidence, translation_time)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	_, err := s.db.Exec(ctx, query,
		result.ID, uuid.Nil, // TODO: Get user ID from context
		result.OriginalText, result.TranslatedText, result.SourceLanguage,
		result.TargetLanguage, result.Confidence, result.TranslationTime,
	)
	if err != nil {
		s.logger.Errorf("Failed to store translation: %v", err)
	}
}

// publishTranslationEvent publishes translation events to NATS
func (s *Service) publishTranslationEvent(ctx context.Context, result *models.TranslationResult, eventType string) {
	event := map[string]interface{}{
		"type":            eventType,
		"translation_id":  result.ID.String(),
		"source_language": result.SourceLanguage,
		"target_language": result.TargetLanguage,
		"original_text":   result.OriginalText,
		"translated_text": result.TranslatedText,
		"confidence":      result.Confidence,
		"timestamp":       time.Now().UTC(),
	}

	subject := fmt.Sprintf("translation.text.%s", result.ID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishAudioTranslationEvent publishes audio translation events to NATS
func (s *Service) publishAudioTranslationEvent(ctx context.Context, result *models.AudioTranslationResult, eventType string) {
	event := map[string]interface{}{
		"type":            eventType,
		"translation_id":  result.ID.String(),
		"source_language": result.SourceLanguage,
		"target_language": result.TargetLanguage,
		"original_text":   result.OriginalText,
		"translated_text": result.TranslatedText,
		"timestamp":       time.Now().UTC(),
	}

	subject := fmt.Sprintf("translation.audio.%s", result.ID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishLanguagePreferenceEvent publishes language preference events to NATS
func (s *Service) publishLanguagePreferenceEvent(ctx context.Context, userID uuid.UUID, language string) {
	event := map[string]interface{}{
		"type":      "language_preference_updated",
		"user_id":   userID.String(),
		"language":  language,
		"timestamp": time.Now().UTC(),
	}

	subject := fmt.Sprintf("translation.preferences.%s", userID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}
