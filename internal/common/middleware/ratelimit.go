package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/sirupsen/logrus"
)

// RateLimitConfig holds rate limiting configuration
type RateLimitConfig struct {
	Requests int
	Window   time.Duration
	Redis    *cache.Client
	Logger   *logrus.Logger
}

// RateLimitMiddleware implements rate limiting using Redis
func RateLimitMiddleware(config *RateLimitConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get client IP
		clientIP := c.ClientIP()

		// Create rate limit key
		key := "rate_limit:" + clientIP

		// Check rate limit
		allowed, err := config.Redis.RateLimit(c.Request.Context(), key, config.Requests, config.Window)
		if err != nil {
			config.Logger.Errorf("Rate limit check failed: %v", err)
			// Allow request on error to avoid blocking legitimate users
			c.Next()
			return
		}

		if !allowed {
			c.Header("X-RateLimit-Limit", strconv.Itoa(config.Requests))
			c.Header("X-RateLimit-Remaining", "0")
			c.Header("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(config.Window).Unix(), 10))

			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":       "Rate limit exceeded",
				"retry_after": int(config.Window.Seconds()),
			})
			c.Abort()
			return
		}

		// Get remaining requests
		remaining, err := config.Redis.ZCard(c.Request.Context(), key).Result()
		if err == nil {
			c.Header("X-RateLimit-Limit", strconv.Itoa(config.Requests))
			c.Header("X-RateLimit-Remaining", strconv.FormatInt(int64(config.Requests)-remaining, 10))
			c.Header("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(config.Window).Unix(), 10))
		}

		c.Next()
	}
}

// UserRateLimitMiddleware implements rate limiting per user
func UserRateLimitMiddleware(config *RateLimitConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get user ID from context (requires auth middleware to run first)
		userID, exists := c.Get("user_id")
		if !exists {
			// If no user ID, fall back to IP-based rate limiting
			RateLimitMiddleware(config)(c)
			return
		}

		// Create rate limit key for user
		key := "user_rate_limit:" + userID.(string)

		// Check rate limit
		allowed, err := config.Redis.RateLimit(c.Request.Context(), key, config.Requests, config.Window)
		if err != nil {
			config.Logger.Errorf("User rate limit check failed: %v", err)
			c.Next()
			return
		}

		if !allowed {
			c.Header("X-RateLimit-Limit", strconv.Itoa(config.Requests))
			c.Header("X-RateLimit-Remaining", "0")
			c.Header("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(config.Window).Unix(), 10))

			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":       "Rate limit exceeded",
				"retry_after": int(config.Window.Seconds()),
			})
			c.Abort()
			return
		}

		// Get remaining requests
		remaining, err := config.Redis.ZCard(c.Request.Context(), key).Result()
		if err == nil {
			c.Header("X-RateLimit-Limit", strconv.Itoa(config.Requests))
			c.Header("X-RateLimit-Remaining", strconv.FormatInt(int64(config.Requests)-remaining, 10))
			c.Header("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(config.Window).Unix(), 10))
		}

		c.Next()
	}
}
