package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/auth"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/chat"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/database"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/logger"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/middleware"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/pubsub"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/feed"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/media"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/notification"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/translation"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/user"
)

func main() {
	// Initialize logger
	loggerConfig := &logger.Config{
		Level:  getEnv("LOG_LEVEL", "info"),
		Format: getEnv("LOG_FORMAT", "json"),
		Output: getEnv("LOG_OUTPUT", "stdout"),
	}
	appLogger := logger.NewLogger(loggerConfig)

	// Initialize database
	dbConfig := &database.Config{
		Host:     getEnv("DB_HOST", "localhost"),
		Port:     getEnv("DB_PORT", "5432"),
		User:     getEnv("DB_USER", "jinsoku"),
		Password: getEnv("DB_PASSWORD", "jinsoku-password-123"),
		Database: getEnv("DB_NAME", "jinsoku"),
		SSLMode:  getEnv("DB_SSLMODE", "disable"),
		MaxConns: 20,
		MinConns: 5,
	}

	db, err := database.NewPool(dbConfig, appLogger)
	if err != nil {
		appLogger.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Initialize Redis
	redisConfig := &cache.Config{
		Host:     getEnv("REDIS_HOST", "localhost"),
		Port:     getEnv("REDIS_PORT", "6379"),
		Password: getEnv("REDIS_PASSWORD", ""),
		DB:       0,
		PoolSize: 10,
	}

	redisClient, err := cache.NewClient(redisConfig, appLogger)
	if err != nil {
		appLogger.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer redisClient.Close()

	// Initialize NATS
	natsConfig := &pubsub.Config{
		URL: getEnv("NATS_URL", "nats://localhost:4222"),
	}

	natsClient, err := pubsub.NewClient(natsConfig, appLogger)
	if err != nil {
		appLogger.Fatalf("Failed to connect to NATS: %v", err)
	}
	defer natsClient.Close()

	// Initialize auth service
	authConfig := &auth.Config{
		JWTSecret:            getEnv("JWT_SECRET", "your-jwt-secret-change-in-production"),
		JWTExpiry:            time.Duration(15) * time.Minute,
		RefreshSecret:        getEnv("REFRESH_SECRET", "your-refresh-secret-change-in-production"),
		RefreshExpiry:        time.Duration(7) * 24 * time.Hour,
		GoogleClientID:       getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret:   getEnv("GOOGLE_CLIENT_SECRET", ""),
		LinkedInClientID:     getEnv("LINKEDIN_CLIENT_ID", ""),
		LinkedInClientSecret: getEnv("LINKEDIN_CLIENT_SECRET", ""),
		GitHubClientID:       getEnv("GITHUB_CLIENT_ID", ""),
		GitHubClientSecret:   getEnv("GITHUB_CLIENT_SECRET", ""),
	}

	authService := auth.NewService(db, redisClient, appLogger, authConfig)
	authHandler := auth.NewHandler(authService, appLogger)

	// Initialize user service
	userService := user.NewService(db, redisClient, natsClient, appLogger)
	userHandler := user.NewHandler(userService, appLogger)

	// Initialize chat service
	chatService := chat.NewService(db, redisClient, natsClient, appLogger)
	chatHandler := chat.NewHandler(chatService, appLogger)

	// Initialize feed service
	feedService := feed.NewService(db, redisClient, natsClient, appLogger)
	feedHandler := feed.NewHandler(feedService, appLogger)

	// Initialize media service
	mediaService := media.NewService(db, redisClient, natsClient, appLogger)
	mediaHandler := media.NewHandler(mediaService, appLogger)

	// Initialize translation service
	translationConfig := &translation.Config{
		DeepgramAPIKey:     getEnv("DEEPGRAM_API_KEY", ""),
		DeepgramAPIURL:     getEnv("DEEPGRAM_API_URL", "https://api.deepgram.com"),
		GoogleAPIKey:       getEnv("GOOGLE_API_KEY", ""),
		GoogleTranslateURL: getEnv("GOOGLE_TRANSLATE_URL", "https://translation.googleapis.com/language/translate/v2"),
		ElevenLabsAPIKey:   getEnv("ELEVEN_LABS_API_KEY", ""),
		ElevenLabsAPIURL:   getEnv("ELEVEN_LABS_API_URL", "https://api.elevenlabs.io"),
		CacheTTL:           24 * time.Hour,
	}
	translationService := translation.NewService(db, redisClient, natsClient, appLogger, translationConfig)
	translationHandler := translation.NewHandler(translationService, appLogger)

	// Initialize notification service
	notificationConfig := &notification.Config{
		FCMAPIKey:      getEnv("FCM_API_KEY", ""),
		FCMAPIURL:      getEnv("FCM_API_URL", "https://fcm.googleapis.com/fcm/send"),
		APNsKeyID:      getEnv("APNS_KEY_ID", ""),
		APNsTeamID:     getEnv("APNS_TEAM_ID", ""),
		APNsBundleID:   getEnv("APNS_BUNDLE_ID", ""),
		APNsPrivateKey: getEnv("APNS_PRIVATE_KEY", ""),
		SendGridAPIKey: getEnv("SENDGRID_API_KEY", ""),
		SendGridAPIURL: getEnv("SENDGRID_API_URL", "https://api.sendgrid.com/v3/mail/send"),
		FromEmail:      getEnv("FROM_EMAIL", "noreply@jinsoku.com"),
		FromName:       getEnv("FROM_NAME", "Jinsoku"),
		BatchSize:      100,
		RetryAttempts:  3,
		RetryDelay:     5 * time.Second,
	}
	notificationService := notification.NewService(db, redisClient, natsClient, appLogger, notificationConfig)
	notificationHandler := notification.NewHandler(notificationService, appLogger)

	// Initialize Gin router
	gin.SetMode(getEnv("GIN_MODE", "debug"))
	router := gin.New()

	// Middleware
	router.Use(gin.Logger())
	router.Use(gin.Recovery())
	router.Use(middleware.CORSMiddleware())

	// Health check
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "ok",
			"timestamp": time.Now().UTC(),
			"service":   "api-gateway",
		})
	})

	// API routes
	api := router.Group("/api/v1")
	{
		// Auth routes
		authHandler.RegisterRoutes(api)

		// User/Profile routes
		userHandler.RegisterRoutes(api)

		// Chat routes
		chatHandler.RegisterRoutes(api)

		// Feed routes
		feedHandler.RegisterRoutes(api)

		// Media routes
		mediaHandler.RegisterRoutes(api)

		// Translation routes
		translationHandler.RegisterRoutes(api)

		// Notification routes
		notificationHandler.RegisterRoutes(api)

		// TODO: Add other service routes
		// etc.
	}

	// Start server
	port := getEnv("PORT", "8080")
	server := &http.Server{
		Addr:    ":" + port,
		Handler: router,
	}

	// Graceful shutdown
	go func() {
		appLogger.Infof("API Gateway server starting on port %s", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			appLogger.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	appLogger.Info("Shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		appLogger.Errorf("Server forced to shutdown: %v", err)
	}

	appLogger.Info("Server exited")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
