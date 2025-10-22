package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/database"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"golang.org/x/oauth2/linkedin"
)

// Service handles authentication operations
type Service struct {
	db     *database.Pool
	cache  *cache.Client
	logger *logrus.Logger
	config *Config
}

// Config holds authentication configuration
type Config struct {
	JWTSecret            string
	JWTExpiry            time.Duration
	RefreshSecret        string
	RefreshExpiry        time.Duration
	GoogleClientID       string
	GoogleClientSecret   string
	LinkedInClientID     string
	LinkedInClientSecret string
	GitHubClientID       string
	GitHubClientSecret   string
}

// NewService creates a new auth service
func NewService(db *database.Pool, cache *cache.Client, logger *logrus.Logger, config *Config) *Service {
	return &Service{
		db:     db,
		cache:  cache,
		logger: logger,
		config: config,
	}
}

// Register creates a new user account
func (s *Service) Register(ctx context.Context, req *models.CreateUserRequest) (*models.User, error) {
	// Check if user already exists
	var existingUser models.User
	err := s.db.QueryRow(ctx, "SELECT id FROM users WHERE email = $1", req.Email).Scan(&existingUser.ID)
	if err == nil {
		return nil, fmt.Errorf("user with email %s already exists", req.Email)
	} else if err != pgx.ErrNoRows {
		return nil, fmt.Errorf("failed to check existing user: %w", err)
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	// Create user
	user := &models.User{
		ID:           uuid.New(),
		Email:        req.Email,
		PasswordHash: string(hashedPassword),
		Phone:        &req.Phone,
		IsActive:     true,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	// Insert user
	_, err = s.db.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, phone, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, user.ID, user.Email, user.PasswordHash, user.Phone, user.IsActive, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	s.logger.Infof("User registered successfully: %s", user.Email)
	return user, nil
}

// Login authenticates a user
func (s *Service) Login(ctx context.Context, req *models.LoginRequest) (*models.User, string, string, error) {
	// Get user by email
	var user models.User
	err := s.db.QueryRow(ctx, `
		SELECT id, email, password_hash, is_active, created_at, updated_at
		FROM users WHERE email = $1
	`, req.Email).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.IsActive, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, "", "", fmt.Errorf("invalid credentials")
		}
		return nil, "", "", fmt.Errorf("failed to get user: %w", err)
	}

	// Check if user is active
	if !user.IsActive {
		return nil, "", "", fmt.Errorf("account is deactivated")
	}

	// Verify password
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password))
	if err != nil {
		return nil, "", "", fmt.Errorf("invalid credentials")
	}

	// Generate tokens
	accessToken, refreshToken, err := s.generateTokens(user.ID, user.Email)
	if err != nil {
		return nil, "", "", fmt.Errorf("failed to generate tokens: %w", err)
	}

	// Store refresh token in cache
	if err := s.cache.Set(ctx, fmt.Sprintf("refresh_token:%s", user.ID.String()), refreshToken, s.config.RefreshExpiry); err != nil {
		s.logger.Errorf("Failed to store refresh token: %v", err)
	}

	s.logger.Infof("User logged in successfully: %s", user.Email)
	return &user, accessToken, refreshToken, nil
}

// RefreshToken generates new access token using refresh token
func (s *Service) RefreshToken(ctx context.Context, refreshToken string) (string, string, error) {
	// Parse refresh token
	token, err := jwt.ParseWithClaims(refreshToken, &jwt.RegisteredClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(s.config.RefreshSecret), nil
	})
	if err != nil {
		return "", "", fmt.Errorf("invalid refresh token: %w", err)
	}

	claims, ok := token.Claims.(*jwt.RegisteredClaims)
	if !ok || !token.Valid {
		return "", "", fmt.Errorf("invalid refresh token")
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return "", "", fmt.Errorf("invalid user ID in token")
	}

	// Verify refresh token exists in cache
	cachedToken, err := s.cache.Get(ctx, fmt.Sprintf("refresh_token:%s", userID.String())).Result()
	if err != nil || cachedToken != refreshToken {
		return "", "", fmt.Errorf("refresh token not found or expired")
	}

	// Get user
	var user models.User
	err = s.db.QueryRow(ctx, `
		SELECT id, email, is_active FROM users WHERE id = $1
	`, userID).Scan(&user.ID, &user.Email, &user.IsActive)
	if err != nil {
		return "", "", fmt.Errorf("failed to get user: %w", err)
	}

	if !user.IsActive {
		return "", "", fmt.Errorf("account is deactivated")
	}

	// Generate new tokens
	newAccessToken, newRefreshToken, err := s.generateTokens(user.ID, user.Email)
	if err != nil {
		return "", "", fmt.Errorf("failed to generate new tokens: %w", err)
	}

	// Update refresh token in cache
	if err := s.cache.Set(ctx, fmt.Sprintf("refresh_token:%s", userID.String()), newRefreshToken, s.config.RefreshExpiry); err != nil {
		s.logger.Errorf("Failed to update refresh token: %v", err)
	}

	return newAccessToken, newRefreshToken, nil
}

// Logout invalidates user tokens
func (s *Service) Logout(ctx context.Context, userID uuid.UUID) error {
	// Remove refresh token from cache
	err := s.cache.Del(ctx, fmt.Sprintf("refresh_token:%s", userID.String()))
	if err != nil {
		s.logger.Errorf("Failed to remove refresh token: %v", err)
	}

	// Add access token to blacklist (optional, for immediate invalidation)
	// This would require storing blacklisted tokens in cache

	s.logger.Infof("User logged out: %s", userID.String())
	return nil
}

// OAuthLogin handles OAuth authentication
func (s *Service) OAuthLogin(ctx context.Context, req *models.OAuthLoginRequest) (*models.User, string, string, error) {
	var userInfo *OAuthUserInfo
	var err error

	switch req.Provider {
	case "google":
		userInfo, err = s.getGoogleUserInfo(ctx, req.Code)
	case "linkedin":
		userInfo, err = s.getLinkedInUserInfo(ctx, req.Code)
	case "github":
		userInfo, err = s.getGitHubUserInfo(ctx, req.Code)
	default:
		return nil, "", "", fmt.Errorf("unsupported OAuth provider: %s", req.Provider)
	}

	if err != nil {
		return nil, "", "", fmt.Errorf("failed to get user info: %w", err)
	}

	// Check if user exists
	var user models.User
	err = s.db.QueryRow(ctx, `
		SELECT id, email, is_active, created_at, updated_at
		FROM users WHERE oauth_provider = $1 AND oauth_id = $2
	`, req.Provider, userInfo.ID).Scan(&user.ID, &user.Email, &user.IsActive, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			// Create new user
			user = models.User{
				ID:            uuid.New(),
				Email:         userInfo.Email,
				OAuthProvider: &req.Provider,
				OAuthID:       &userInfo.ID,
				EmailVerified: true,
				IsActive:      true,
				CreatedAt:     time.Now(),
				UpdatedAt:     time.Now(),
			}

			_, err = s.db.Exec(ctx, `
				INSERT INTO users (id, email, oauth_provider, oauth_id, email_verified, is_active, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`, user.ID, user.Email, user.OAuthProvider, user.OAuthID, user.EmailVerified, user.IsActive, user.CreatedAt, user.UpdatedAt)
			if err != nil {
				return nil, "", "", fmt.Errorf("failed to create OAuth user: %w", err)
			}
		} else {
			return nil, "", "", fmt.Errorf("failed to check existing user: %w", err)
		}
	}

	if !user.IsActive {
		return nil, "", "", fmt.Errorf("account is deactivated")
	}

	// Generate tokens
	accessToken, refreshToken, err := s.generateTokens(user.ID, user.Email)
	if err != nil {
		return nil, "", "", fmt.Errorf("failed to generate tokens: %w", err)
	}

	// Store refresh token in cache
	if err := s.cache.Set(ctx, fmt.Sprintf("refresh_token:%s", user.ID.String()), refreshToken, s.config.RefreshExpiry); err != nil {
		s.logger.Errorf("Failed to store refresh token: %v", err)
	}

	s.logger.Infof("OAuth user logged in successfully: %s", user.Email)
	return &user, accessToken, refreshToken, nil
}

// RequestPasswordReset initiates password reset process
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	// Check if user exists
	var userID uuid.UUID
	err := s.db.QueryRow(ctx, "SELECT id FROM users WHERE email = $1", email).Scan(&userID)
	if err != nil {
		if err == pgx.ErrNoRows {
			// Don't reveal if user exists or not
			return nil
		}
		return fmt.Errorf("failed to check user: %w", err)
	}

	// Generate reset token
	resetToken, err := s.generateResetToken()
	if err != nil {
		return fmt.Errorf("failed to generate reset token: %w", err)
	}

	// Store reset token in cache (expires in 1 hour)
	if err := s.cache.Set(ctx, fmt.Sprintf("reset_token:%s", userID.String()), resetToken, time.Hour); err != nil {
		return fmt.Errorf("failed to store reset token: %w", err)
	}

	// TODO: Send email with reset link
	s.logger.Infof("Password reset requested for user: %s", email)
	return nil
}

// ResetPassword resets user password using reset token
func (s *Service) ResetPassword(ctx context.Context, email, resetToken, newPassword string) error {
	// Get user
	var userID uuid.UUID
	err := s.db.QueryRow(ctx, "SELECT id FROM users WHERE email = $1", email).Scan(&userID)
	if err != nil {
		return fmt.Errorf("user not found")
	}

	// Verify reset token
	cachedToken, err := s.cache.Get(ctx, fmt.Sprintf("reset_token:%s", userID.String())).Result()
	if err != nil || cachedToken != resetToken {
		return fmt.Errorf("invalid or expired reset token")
	}

	// Hash new password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	// Update password
	_, err = s.db.Exec(ctx, `
		UPDATE users SET password_hash = $1, updated_at = NOW()
		WHERE id = $2
	`, string(hashedPassword), userID)
	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	// Remove reset token
	s.cache.Del(ctx, fmt.Sprintf("reset_token:%s", userID.String()))

	s.logger.Infof("Password reset successfully for user: %s", email)
	return nil
}

// generateTokens creates JWT access and refresh tokens
func (s *Service) generateTokens(userID uuid.UUID, email string) (string, string, error) {
	// Access token
	accessClaims := jwt.RegisteredClaims{
		Subject:   userID.String(),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(s.config.JWTExpiry)),
		Issuer:    "jinsoku",
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessTokenString, err := accessToken.SignedString([]byte(s.config.JWTSecret))
	if err != nil {
		return "", "", err
	}

	// Refresh token
	refreshClaims := jwt.RegisteredClaims{
		Subject:   userID.String(),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(s.config.RefreshExpiry)),
		Issuer:    "jinsoku",
	}

	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshTokenString, err := refreshToken.SignedString([]byte(s.config.RefreshSecret))
	if err != nil {
		return "", "", err
	}

	return accessTokenString, refreshTokenString, nil
}

// generateResetToken creates a secure random token
func (s *Service) generateResetToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// OAuthUserInfo represents OAuth user information
type OAuthUserInfo struct {
	ID    string
	Email string
	Name  string
}

// getGoogleUserInfo retrieves user info from Google OAuth
func (s *Service) getGoogleUserInfo(ctx context.Context, code string) (*OAuthUserInfo, error) {
	config := &oauth2.Config{
		ClientID:     s.config.GoogleClientID,
		ClientSecret: s.config.GoogleClientSecret,
		RedirectURL:  "http://localhost:3000/auth/callback/google",
		Scopes:       []string{"openid", "profile", "email"},
		Endpoint:     google.Endpoint,
	}

	_, err := config.Exchange(ctx, code)
	if err != nil {
		return nil, err
	}

	// TODO: Make HTTP request to Google API to get user info
	// This is a simplified implementation
	return &OAuthUserInfo{
		ID:    "google_user_id",
		Email: "user@example.com",
		Name:  "User Name",
	}, nil
}

// getLinkedInUserInfo retrieves user info from LinkedIn OAuth
func (s *Service) getLinkedInUserInfo(ctx context.Context, code string) (*OAuthUserInfo, error) {
	config := &oauth2.Config{
		ClientID:     s.config.LinkedInClientID,
		ClientSecret: s.config.LinkedInClientSecret,
		RedirectURL:  "http://localhost:3000/auth/callback/linkedin",
		Scopes:       []string{"r_liteprofile", "r_emailaddress"},
		Endpoint:     linkedin.Endpoint,
	}

	_, err := config.Exchange(ctx, code)
	if err != nil {
		return nil, err
	}

	// TODO: Make HTTP request to LinkedIn API to get user info
	return &OAuthUserInfo{
		ID:    "linkedin_user_id",
		Email: "user@example.com",
		Name:  "User Name",
	}, nil
}

// getGitHubUserInfo retrieves user info from GitHub OAuth
func (s *Service) getGitHubUserInfo(ctx context.Context, code string) (*OAuthUserInfo, error) {
	// TODO: Implement GitHub OAuth
	return &OAuthUserInfo{
		ID:    "github_user_id",
		Email: "user@example.com",
		Name:  "User Name",
	}, nil
}
