package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
)

type Topics struct {
	ERPChanged        string
	RequestCreated    string
	StatusChanged     string
	IntegrationFailed string
}

func NewTopics(prefix string) Topics {
	prefix = strings.TrimSuffix(strings.TrimSpace(prefix), ".")
	if prefix == "" {
		prefix = "accessflow"
	}
	return Topics{
		ERPChanged:        prefix + ".erp.access-request.changed",
		RequestCreated:    prefix + ".access-request.created",
		StatusChanged:     prefix + ".access-request.status-changed",
		IntegrationFailed: prefix + ".integration.failed",
	}
}

type Event struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Version    int             `json:"version"`
	Producer   string          `json:"producer"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

type Producer struct {
	writer *kafkago.Writer
	log    *slog.Logger
}

func NewProducer(brokers []string, clientID string, log *slog.Logger) *Producer {
	return &Producer{
		writer: &kafkago.Writer{
			Addr:                   kafkago.TCP(brokers...),
			RequiredAcks:           kafkago.RequireAll,
			Async:                  false,
			AllowAutoTopicCreation: false,
			BatchTimeout:           10 * time.Millisecond,
			WriteTimeout:           10 * time.Second,
			ReadTimeout:            10 * time.Second,
			Logger:                 kafkago.LoggerFunc(func(msg string, args ...any) { log.Debug("kafka", "message", msg, "args", args) }),
			ErrorLogger:            kafkago.LoggerFunc(func(msg string, args ...any) { log.Error("kafka", "message", msg, "args", args) }),
		},
		log: log,
	}
}

func (p *Producer) Publish(ctx context.Context, topic, key, eventType, producer string, payload any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal event payload: %w", err)
	}
	event := Event{
		ID:         uuid.NewString(),
		Type:       eventType,
		Version:    1,
		Producer:   producer,
		OccurredAt: time.Now().UTC(),
		Payload:    body,
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		return "", fmt.Errorf("marshal event: %w", err)
	}
	err = p.writer.WriteMessages(ctx, kafkago.Message{
		Topic: topic,
		Key:   []byte(key),
		Value: encoded,
		Time:  event.OccurredAt,
	})
	if err != nil {
		return event.ID, fmt.Errorf("publish to %s: %w", topic, err)
	}
	return event.ID, nil
}

func (p *Producer) Close() error {
	return p.writer.Close()
}

type Handler func(ctx context.Context, event Event) error

type Consumer struct {
	reader       *kafkago.Reader
	log          *slog.Logger
	failed       *Producer
	topic        string
	failureTopic string
}

func NewConsumer(brokers []string, topic, groupID, clientID string, log *slog.Logger, failed *Producer, failureTopic string) *Consumer {
	return &Consumer{
		reader: kafkago.NewReader(kafkago.ReaderConfig{
			Brokers:        brokers,
			Topic:          topic,
			GroupID:        groupID,
			MinBytes:       1,
			MaxBytes:       4 << 20,
			MaxWait:        500 * time.Millisecond,
			CommitInterval: 0,
			StartOffset:    kafkago.LastOffset,
			Logger:         kafkago.LoggerFunc(func(msg string, args ...any) { log.Debug("kafka", "message", msg, "args", args) }),
			ErrorLogger:    kafkago.LoggerFunc(func(msg string, args ...any) { log.Error("kafka", "message", msg, "args", args) }),
		}),
		log:          log,
		failed:       failed,
		topic:        topic,
		failureTopic: failureTopic,
	}
}

func (c *Consumer) Run(ctx context.Context, handler Handler) error {
	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("fetch kafka message: %w", err)
		}
		var event Event
		if err := json.Unmarshal(msg.Value, &event); err != nil {
			c.log.ErrorContext(ctx, "dropping malformed kafka event", "topic", c.topic, "error", err)
			if err := c.reader.CommitMessages(ctx, msg); err != nil {
				return err
			}
			continue
		}

		var handlerErr error
		for attempt := 1; attempt <= 3; attempt++ {
			if handlerErr = handler(ctx, event); handlerErr == nil {
				break
			}
			c.log.WarnContext(ctx, "kafka handler failed", "topic", c.topic, "event_id", event.ID, "attempt", attempt, "error", handlerErr)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Duration(attempt*attempt) * 250 * time.Millisecond):
			}
		}
		if handlerErr != nil {
			if c.failed != nil && c.failureTopic != "" {
				if _, err := c.failed.Publish(ctx, c.failureTopic, event.ID, "consumer.failed", "kafka-consumer", map[string]any{
					"topic":      c.topic,
					"event_id":   event.ID,
					"event_type": event.Type,
					"error":      handlerErr.Error(),
				}); err != nil {
					// The original message is deliberately not committed: it
					// will be redelivered instead of being silently lost.
					return fmt.Errorf("publish failure event: %w", err)
				}
			} else {
				// No DLQ configured. Do not commit a failed message.
				return fmt.Errorf("handler failed for %s: %w", event.ID, handlerErr)
			}
			c.log.ErrorContext(ctx, "kafka event moved to failure path", "topic", c.topic, "event_id", event.ID, "error", handlerErr)
		}
		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			return fmt.Errorf("commit kafka message: %w", err)
		}
	}
}

func (c *Consumer) Close() error { return c.reader.Close() }
