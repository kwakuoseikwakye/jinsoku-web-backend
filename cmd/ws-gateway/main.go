package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/logger"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/middleware"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/pubsub"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/websocket"
)

func main() {
	// Initialize logger
	loggerConfig := &logger.Config{
		Level:  getEnv("LOG_LEVEL", "info"),
		Format: getEnv("LOG_FORMAT", "json"),
		Output: getEnv("LOG_OUTPUT", "stdout"),
	}
	appLogger := logger.NewLogger(loggerConfig)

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

	// Initialize WebSocket service
	wsService := websocket.NewService(redisClient, natsClient, appLogger)
	wsHandler := websocket.NewHandler(wsService, appLogger)

	// Start WebSocket service
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go wsService.Start(ctx)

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
			"status":      "ok",
			"timestamp":   time.Now().UTC(),
			"service":     "ws-gateway",
			"connections": wsService.GetConnectionCount(),
		})
	})

	// WebSocket endpoint
	router.GET("/ws", middleware.AuthMiddleware(&middleware.JWTConfig{
		SecretKey: getEnv("JWT_SECRET", "your-jwt-secret-change-in-production"),
		Issuer:    "jinsoku",
	}, appLogger), wsHandler.HandleWebSocket)

	// Start server
	port := getEnv("PORT", "8081")
	server := &http.Server{
		Addr:    ":" + port,
		Handler: router,
	}

	// Graceful shutdown
	go func() {
		appLogger.Infof("WebSocket Gateway server starting on port %s", port)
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
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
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
