package logger

import (
	"os"
	"strings"

	"github.com/sirupsen/logrus"
)

// Config holds logger configuration
type Config struct {
	Level  string
	Format string
	Output string
}

// NewLogger creates a new logger instance
func NewLogger(config *Config) *logrus.Logger {
	logger := logrus.New()

	// Set log level
	level, err := logrus.ParseLevel(config.Level)
	if err != nil {
		level = logrus.InfoLevel
	}
	logger.SetLevel(level)

	// Set log format
	switch strings.ToLower(config.Format) {
	case "json":
		logger.SetFormatter(&logrus.JSONFormatter{
			TimestampFormat: "2006-01-02T15:04:05.000Z07:00",
		})
	default:
		logger.SetFormatter(&logrus.TextFormatter{
			FullTimestamp:   true,
			TimestampFormat: "2006-01-02 15:04:05",
		})
	}

	// Set output
	switch strings.ToLower(config.Output) {
	case "stdout":
		logger.SetOutput(os.Stdout)
	case "stderr":
		logger.SetOutput(os.Stderr)
	default:
		logger.SetOutput(os.Stdout)
	}

	return logger
}

// NewProductionLogger creates a production-ready logger
func NewProductionLogger() *logrus.Logger {
	return NewLogger(&Config{
		Level:  "info",
		Format: "json",
		Output: "stdout",
	})
}

// NewDevelopmentLogger creates a development logger
func NewDevelopmentLogger() *logrus.Logger {
	return NewLogger(&Config{
		Level:  "debug",
		Format: "text",
		Output: "stdout",
	})
}
