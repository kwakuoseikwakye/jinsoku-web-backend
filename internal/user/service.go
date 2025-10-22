package user

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/database"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/pubsub"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Service handles user and profile operations
type Service struct {
	db     *database.Pool
	cache  *cache.Client
	pubsub *pubsub.Client
	logger *logrus.Logger
}

// Config holds service configuration
type Config struct {
	CacheTTL time.Duration
}

// NewService creates a new user service
func NewService(db *database.Pool, cache *cache.Client, pubsub *pubsub.Client, logger *logrus.Logger) *Service {
	return &Service{
		db:     db,
		cache:  cache,
		pubsub: pubsub,
		logger: logger,
	}
}

// GetUser retrieves a user by ID
func (s *Service) GetUser(ctx context.Context, userID uuid.UUID) (*models.User, error) {
	// Try cache first
	cacheKey := fmt.Sprintf("user:%s", userID.String())
	var user models.User
	err := s.cache.GetJSON(ctx, cacheKey, &user)
	if err == nil {
		return &user, nil
	}

	// Query database
	query := `
		SELECT id, email, phone, oauth_provider, oauth_id, email_verified, is_active, created_at, updated_at
		FROM users WHERE id = $1
	`

	err = s.db.QueryRow(ctx, query, userID).Scan(
		&user.ID, &user.Email, &user.Phone, &user.OAuthProvider, &user.OAuthID,
		&user.EmailVerified, &user.IsActive, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	// Cache the result
	s.cache.SetJSON(ctx, cacheKey, &user, 15*time.Minute)

	return &user, nil
}

// GetUserByEmail retrieves a user by email
func (s *Service) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	query := `
		SELECT id, email, phone, oauth_provider, oauth_id, email_verified, is_active, created_at, updated_at
		FROM users WHERE email = $1
	`

	var user models.User
	err := s.db.QueryRow(ctx, query, email).Scan(
		&user.ID, &user.Email, &user.Phone, &user.OAuthProvider, &user.OAuthID,
		&user.EmailVerified, &user.IsActive, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	return &user, nil
}

// UpdateUser updates user information
func (s *Service) UpdateUser(ctx context.Context, userID uuid.UUID, req *models.UpdateUserRequest) error {
	// Build dynamic query
	setParts := []string{}
	args := []interface{}{}
	argIndex := 1

	if req.Phone != nil {
		setParts = append(setParts, fmt.Sprintf("phone = $%d", argIndex))
		args = append(args, *req.Phone)
		argIndex++
	}

	if req.EmailVerified != nil {
		setParts = append(setParts, fmt.Sprintf("email_verified = $%d", argIndex))
		args = append(args, *req.EmailVerified)
		argIndex++
	}

	if req.IsActive != nil {
		setParts = append(setParts, fmt.Sprintf("is_active = $%d", argIndex))
		args = append(args, *req.IsActive)
		argIndex++
	}

	if len(setParts) == 0 {
		return fmt.Errorf("no fields to update")
	}

	setParts = append(setParts, "updated_at = NOW()")
	args = append(args, userID)

	query := fmt.Sprintf(`
		UPDATE users 
		SET %s 
		WHERE id = $%d
	`, strings.Join(setParts, ", "), argIndex)

	_, err := s.db.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	// Invalidate cache
	cacheKey := fmt.Sprintf("user:%s", userID.String())
	s.cache.Delete(ctx, cacheKey)

	// Publish update event
	s.publishUserUpdate(ctx, userID)

	return nil
}

// GetProfile retrieves a user's profile
func (s *Service) GetProfile(ctx context.Context, userID uuid.UUID) (*models.Profile, error) {
	// Try cache first
	cacheKey := fmt.Sprintf("profile:%s", userID.String())
	var profile models.Profile
	err := s.cache.GetJSON(ctx, cacheKey, &profile)
	if err == nil {
		return &profile, nil
	}

	// Query database
	query := `
		SELECT user_id, display_name, avatar_url, headline, summary, location, website,
		       skills, experience, education, languages, preferred_language, created_at, updated_at
		FROM profiles WHERE user_id = $1
	`

	err = s.db.QueryRow(ctx, query, userID).Scan(
		&profile.UserID, &profile.DisplayName, &profile.AvatarURL, &profile.Headline,
		&profile.Summary, &profile.Location, &profile.Website, &profile.Skills,
		&profile.Experience, &profile.Education, &profile.Languages,
		&profile.PreferredLanguage, &profile.CreatedAt, &profile.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("profile not found")
		}
		return nil, fmt.Errorf("failed to get profile: %w", err)
	}

	// Cache the result
	s.cache.SetJSON(ctx, cacheKey, &profile, 15*time.Minute)

	return &profile, nil
}

// CreateProfile creates a new profile
func (s *Service) CreateProfile(ctx context.Context, userID uuid.UUID, req *models.CreateProfileRequest) (*models.Profile, error) {
	profile := &models.Profile{
		UserID:            userID,
		DisplayName:       req.DisplayName,
		AvatarURL:         req.AvatarURL,
		Headline:          req.Headline,
		Summary:           req.Summary,
		Location:          req.Location,
		Website:           req.Website,
		Skills:            req.Skills,
		Experience:        []models.Experience{}, // TODO: Convert from map[string]interface{}
		Education:         []models.Education{},  // TODO: Convert from map[string]interface{}
		Languages:         req.Languages,
		PreferredLanguage: "en", // Default value
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}

	if req.PreferredLanguage != nil {
		profile.PreferredLanguage = *req.PreferredLanguage
	}

	query := `
		INSERT INTO profiles (user_id, display_name, avatar_url, headline, summary, location, website,
		                     skills, experience, education, languages, preferred_language, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`

	_, err := s.db.Exec(ctx, query,
		profile.UserID, profile.DisplayName, profile.AvatarURL, profile.Headline,
		profile.Summary, profile.Location, profile.Website, profile.Skills,
		profile.Experience, profile.Education, profile.Languages,
		profile.PreferredLanguage, profile.CreatedAt, profile.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create profile: %w", err)
	}

	// Cache the result
	cacheKey := fmt.Sprintf("profile:%s", userID.String())
	s.cache.SetJSON(ctx, cacheKey, profile, 15*time.Minute)

	// Publish profile creation event
	s.publishProfileUpdate(ctx, userID)

	return profile, nil
}

// UpdateProfile updates a user's profile
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, req *models.UpdateProfileRequest) error {
	// Build dynamic query
	setParts := []string{}
	args := []interface{}{}
	argIndex := 1

	if req.DisplayName != nil {
		setParts = append(setParts, fmt.Sprintf("display_name = $%d", argIndex))
		args = append(args, *req.DisplayName)
		argIndex++
	}

	if req.AvatarURL != nil {
		setParts = append(setParts, fmt.Sprintf("avatar_url = $%d", argIndex))
		args = append(args, *req.AvatarURL)
		argIndex++
	}

	if req.Headline != nil {
		setParts = append(setParts, fmt.Sprintf("headline = $%d", argIndex))
		args = append(args, *req.Headline)
		argIndex++
	}

	if req.Summary != nil {
		setParts = append(setParts, fmt.Sprintf("summary = $%d", argIndex))
		args = append(args, *req.Summary)
		argIndex++
	}

	if req.Location != nil {
		setParts = append(setParts, fmt.Sprintf("location = $%d", argIndex))
		args = append(args, *req.Location)
		argIndex++
	}

	if req.Website != nil {
		setParts = append(setParts, fmt.Sprintf("website = $%d", argIndex))
		args = append(args, *req.Website)
		argIndex++
	}

	if req.Skills != nil {
		setParts = append(setParts, fmt.Sprintf("skills = $%d", argIndex))
		args = append(args, *req.Skills)
		argIndex++
	}

	if req.Experience != nil {
		setParts = append(setParts, fmt.Sprintf("experience = $%d", argIndex))
		args = append(args, *req.Experience)
		argIndex++
	}

	if req.Education != nil {
		setParts = append(setParts, fmt.Sprintf("education = $%d", argIndex))
		args = append(args, *req.Education)
		argIndex++
	}

	if req.Languages != nil {
		setParts = append(setParts, fmt.Sprintf("languages = $%d", argIndex))
		args = append(args, *req.Languages)
		argIndex++
	}

	if req.PreferredLanguage != nil {
		setParts = append(setParts, fmt.Sprintf("preferred_language = $%d", argIndex))
		args = append(args, *req.PreferredLanguage)
		argIndex++
	}

	if len(setParts) == 0 {
		return fmt.Errorf("no fields to update")
	}

	setParts = append(setParts, "updated_at = NOW()")
	args = append(args, userID)

	query := fmt.Sprintf(`
		UPDATE profiles 
		SET %s 
		WHERE user_id = $%d
	`, strings.Join(setParts, ", "), argIndex)

	_, err := s.db.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update profile: %w", err)
	}

	// Invalidate cache
	cacheKey := fmt.Sprintf("profile:%s", userID.String())
	s.cache.Delete(ctx, cacheKey)

	// Publish profile update event
	s.publishProfileUpdate(ctx, userID)

	return nil
}

// SearchProfiles searches for profiles based on criteria
func (s *Service) SearchProfiles(ctx context.Context, req *models.SearchProfilesRequest) ([]*models.Profile, int, error) {
	// Build search query
	whereClause := "WHERE 1=1"
	args := []interface{}{}
	argIndex := 1

	if req.Query != "" {
		whereClause += fmt.Sprintf(" AND search_vector @@ plainto_tsquery('english', $%d)", argIndex)
		args = append(args, req.Query)
		argIndex++
	}

	if req.Location != "" {
		whereClause += fmt.Sprintf(" AND location ILIKE $%d", argIndex)
		args = append(args, "%"+req.Location+"%")
		argIndex++
	}

	if req.Skills != nil && len(req.Skills) > 0 {
		whereClause += fmt.Sprintf(" AND skills ?| $%d", argIndex)
		args = append(args, req.Skills)
		argIndex++
	}

	// Count total results
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM profiles %s", whereClause)
	var total int
	err := s.db.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count profiles: %w", err)
	}

	// Get profiles
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	query := fmt.Sprintf(`
		SELECT user_id, display_name, avatar_url, headline, summary, location, website,
		       skills, experience, education, languages, preferred_language, created_at, updated_at
		FROM profiles %s
		ORDER BY updated_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIndex, argIndex+1)

	args = append(args, limit, offset)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to search profiles: %w", err)
	}
	defer rows.Close()

	var profiles []*models.Profile
	for rows.Next() {
		var profile models.Profile
		err := rows.Scan(
			&profile.UserID, &profile.DisplayName, &profile.AvatarURL, &profile.Headline,
			&profile.Summary, &profile.Location, &profile.Website, &profile.Skills,
			&profile.Experience, &profile.Education, &profile.Languages,
			&profile.PreferredLanguage, &profile.CreatedAt, &profile.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan profile: %w", err)
		}
		profiles = append(profiles, &profile)
	}

	return profiles, total, nil
}

// CreateConnection creates a connection request between users
func (s *Service) CreateConnection(ctx context.Context, userID, connectedUserID uuid.UUID) error {
	// Check if connection already exists
	var exists bool
	checkQuery := `
		SELECT EXISTS(
			SELECT 1 FROM connections 
			WHERE (user_id = $1 AND connected_user_id = $2) 
			OR (user_id = $2 AND connected_user_id = $1)
		)
	`
	err := s.db.QueryRow(ctx, checkQuery, userID, connectedUserID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check connection: %w", err)
	}

	if exists {
		return fmt.Errorf("connection already exists")
	}

	// Create connection
	query := `
		INSERT INTO connections (user_id, connected_user_id, status, created_at)
		VALUES ($1, $2, 'pending', NOW())
	`

	_, err = s.db.Exec(ctx, query, userID, connectedUserID)
	if err != nil {
		return fmt.Errorf("failed to create connection: %w", err)
	}

	// Publish connection event
	s.publishConnectionEvent(ctx, userID, connectedUserID, "connection_requested")

	return nil
}

// UpdateConnectionStatus updates the status of a connection
func (s *Service) UpdateConnectionStatus(ctx context.Context, userID, connectedUserID uuid.UUID, status string) error {
	query := `
		UPDATE connections 
		SET status = $1, updated_at = NOW()
		WHERE user_id = $2 AND connected_user_id = $3
	`

	_, err := s.db.Exec(ctx, query, status, userID, connectedUserID)
	if err != nil {
		return fmt.Errorf("failed to update connection: %w", err)
	}

	// Publish connection event
	s.publishConnectionEvent(ctx, userID, connectedUserID, fmt.Sprintf("connection_%s", status))

	return nil
}

// GetConnections retrieves user connections
func (s *Service) GetConnections(ctx context.Context, userID uuid.UUID, status string) ([]*models.Connection, error) {
	whereClause := "WHERE user_id = $1"
	args := []interface{}{userID}
	argIndex := 2

	if status != "" {
		whereClause += fmt.Sprintf(" AND status = $%d", argIndex)
		args = append(args, status)
		argIndex++
	}

	query := fmt.Sprintf(`
		SELECT id, user_id, connected_user_id, status, created_at, updated_at
		FROM connections %s
		ORDER BY created_at DESC
	`, whereClause)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get connections: %w", err)
	}
	defer rows.Close()

	var connections []*models.Connection
	for rows.Next() {
		var conn models.Connection
		err := rows.Scan(
			&conn.ID, &conn.UserID, &conn.ConnectedUserID, &conn.Status,
			&conn.CreatedAt, &conn.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan connection: %w", err)
		}
		connections = append(connections, &conn)
	}

	return connections, nil
}

// GetConnectionRequests retrieves pending connection requests for a user
func (s *Service) GetConnectionRequests(ctx context.Context, userID uuid.UUID) ([]*models.Connection, error) {
	query := `
		SELECT id, user_id, connected_user_id, status, created_at, updated_at
		FROM connections 
		WHERE connected_user_id = $1 AND status = 'pending'
		ORDER BY created_at DESC
	`

	rows, err := s.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection requests: %w", err)
	}
	defer rows.Close()

	var connections []*models.Connection
	for rows.Next() {
		var conn models.Connection
		err := rows.Scan(
			&conn.ID, &conn.UserID, &conn.ConnectedUserID, &conn.Status,
			&conn.CreatedAt, &conn.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan connection: %w", err)
		}
		connections = append(connections, &conn)
	}

	return connections, nil
}

// publishUserUpdate publishes user update events
func (s *Service) publishUserUpdate(ctx context.Context, userID uuid.UUID) {
	event := map[string]interface{}{
		"type":      "user_updated",
		"user_id":   userID.String(),
		"timestamp": time.Now().UTC(),
	}

	s.pubsub.PublishJSON(ctx, "user.updates", event)
}

// publishProfileUpdate publishes profile update events
func (s *Service) publishProfileUpdate(ctx context.Context, userID uuid.UUID) {
	event := map[string]interface{}{
		"type":      "profile_updated",
		"user_id":   userID.String(),
		"timestamp": time.Now().UTC(),
	}

	s.pubsub.PublishJSON(ctx, "profile.updates", event)
}

// publishConnectionEvent publishes connection events
func (s *Service) publishConnectionEvent(ctx context.Context, userID, connectedUserID uuid.UUID, eventType string) {
	event := map[string]interface{}{
		"type":              eventType,
		"user_id":           userID.String(),
		"connected_user_id": connectedUserID.String(),
		"timestamp":         time.Now().UTC(),
	}

	s.pubsub.PublishJSON(ctx, "connection.events", event)
}
