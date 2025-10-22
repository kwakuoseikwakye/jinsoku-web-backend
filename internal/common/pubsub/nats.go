package pubsub

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/sirupsen/logrus"
)

// Config holds NATS configuration
type Config struct {
	URL     string
	Cluster string
	Client  string
}

// Client wraps nats.Conn with additional methods
type Client struct {
	*nats.Conn
	js     nats.JetStreamContext
	config *Config
	logger *logrus.Logger
}

// NewClient creates a new NATS client
func NewClient(config *Config, logger *logrus.Logger) (*Client, error) {
	opts := []nats.Option{
		nats.Name(config.Client),
		nats.Timeout(10 * time.Second),
		nats.ReconnectWait(2 * time.Second),
		nats.MaxReconnects(-1),
		nats.DisconnectErrHandler(func(nc *nats.Conn, err error) {
			logger.Warnf("NATS disconnected: %v", err)
		}),
		nats.ReconnectHandler(func(nc *nats.Conn) {
			logger.Info("NATS reconnected")
		}),
		nats.ClosedHandler(func(nc *nats.Conn) {
			logger.Info("NATS connection closed")
		}),
	}

	nc, err := nats.Connect(config.URL, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to NATS: %w", err)
	}

	// Create JetStream context
	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("failed to create JetStream context: %w", err)
	}

	logger.Info("NATS client created successfully")

	return &Client{
		Conn:   nc,
		js:     js,
		config: config,
		logger: logger,
	}, nil
}

// Close closes the NATS connection
func (c *Client) Close() {
	c.Conn.Close()
}

// PublishJSON publishes a JSON message to a subject
func (c *Client) PublishJSON(ctx context.Context, subject string, message interface{}) error {
	jsonData, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	return c.Publish(subject, jsonData)
}

// PublishJSONWithReply publishes a JSON message with reply subject
func (c *Client) PublishJSONWithReply(ctx context.Context, subject, reply string, message interface{}) error {
	jsonData, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	return c.PublishRequest(subject, reply, jsonData)
}

// SubscribeJSON subscribes to a subject and unmarshals JSON messages
func (c *Client) SubscribeJSON(ctx context.Context, subject string, handler func(subject string, message interface{})) error {
	sub, err := c.Subscribe(subject, func(msg *nats.Msg) {
		var data interface{}
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			c.logger.Errorf("Failed to unmarshal message: %v", err)
			return
		}
		handler(msg.Subject, data)
	})
	if err != nil {
		return fmt.Errorf("failed to subscribe: %w", err)
	}

	// Wait for context cancellation
	<-ctx.Done()
	sub.Unsubscribe()
	return ctx.Err()
}

// QueueSubscribeJSON subscribes to a subject with queue group
func (c *Client) QueueSubscribeJSON(ctx context.Context, subject, queue string, handler func(subject string, message interface{})) error {
	sub, err := c.QueueSubscribe(subject, queue, func(msg *nats.Msg) {
		var data interface{}
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			c.logger.Errorf("Failed to unmarshal message: %v", err)
			return
		}
		handler(msg.Subject, data)
	})
	if err != nil {
		return fmt.Errorf("failed to queue subscribe: %w", err)
	}

	// Wait for context cancellation
	<-ctx.Done()
	sub.Unsubscribe()
	return ctx.Err()
}

// RequestJSON sends a request and waits for a JSON response
func (c *Client) RequestJSON(ctx context.Context, subject string, request interface{}, response interface{}, timeout time.Duration) error {
	jsonData, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	msg, err := c.RequestWithContext(ctx, subject, jsonData)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}

	return json.Unmarshal(msg.Data, response)
}

// CreateStream creates a JetStream stream
func (c *Client) CreateStream(ctx context.Context, name string, subjects []string) error {
	stream, err := c.js.StreamInfo(name)
	if err != nil && err != nats.ErrStreamNotFound {
		return fmt.Errorf("failed to get stream info: %w", err)
	}

	if stream != nil {
		c.logger.Infof("Stream %s already exists", name)
		return nil
	}

	_, err = c.js.AddStream(&nats.StreamConfig{
		Name:     name,
		Subjects: subjects,
		Storage:  nats.FileStorage,
		MaxAge:   24 * time.Hour,
	})
	if err != nil {
		return fmt.Errorf("failed to create stream: %w", err)
	}

	c.logger.Infof("Stream %s created successfully", name)
	return nil
}

// PublishToStream publishes a message to a JetStream stream
func (c *Client) PublishToStream(ctx context.Context, subject string, message interface{}) error {
	jsonData, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	_, err = c.js.Publish(subject, jsonData)
	return err
}

// SubscribeToStream subscribes to a JetStream stream
func (c *Client) SubscribeToStream(ctx context.Context, subject string, handler func(subject string, message interface{})) error {
	sub, err := c.js.Subscribe(subject, func(msg *nats.Msg) {
		var data interface{}
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			c.logger.Errorf("Failed to unmarshal message: %v", err)
			return
		}
		handler(msg.Subject, data)
		msg.Ack()
	})
	if err != nil {
		return fmt.Errorf("failed to subscribe to stream: %w", err)
	}

	// Wait for context cancellation
	<-ctx.Done()
	sub.Unsubscribe()
	return ctx.Err()
}

// QueueSubscribeToStream subscribes to a JetStream stream with queue group
func (c *Client) QueueSubscribeToStream(ctx context.Context, subject, queue string, handler func(subject string, message interface{})) error {
	sub, err := c.js.QueueSubscribe(subject, queue, func(msg *nats.Msg) {
		var data interface{}
		if err := json.Unmarshal(msg.Data, &data); err != nil {
			c.logger.Errorf("Failed to unmarshal message: %v", err)
			return
		}
		handler(msg.Subject, data)
		msg.Ack()
	})
	if err != nil {
		return fmt.Errorf("failed to queue subscribe to stream: %w", err)
	}

	// Wait for context cancellation
	<-ctx.Done()
	sub.Unsubscribe()
	return ctx.Err()
}
