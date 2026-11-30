package messaging

import (
	"context"
	"errors"

	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// ConsumerHandler processes a single Kafka message.
type ConsumerHandler func(ctx context.Context, message kafka.Message) error

// ConsumeTopic reads messages from a Kafka reader until the context is cancelled.
func ConsumeTopic(ctx context.Context, reader *kafka.Reader, topic string, log *logrus.Logger, handler ConsumerHandler) {
	if reader == nil {
		log.WithField("topic", topic).Warn("kafka reader is disabled or nil; skipping consumer")
		return
	}
	defer func() {
		if err := reader.Close(); err != nil {
			log.WithError(err).WithField("topic", topic).Warn("failed to close kafka reader")
		}
	}()

	log.WithField("topic", topic).Info("started consuming kafka topic")

	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				log.WithField("topic", topic).Info("stopping kafka consumer")
				return
			}
			log.WithError(err).WithField("topic", topic).Error("failed to fetch kafka message")
			continue
		}

		if err := handler(ctx, msg); err != nil {
			log.WithError(err).WithFields(logrus.Fields{
				"topic":     topic,
				"partition": msg.Partition,
				"offset":    msg.Offset,
			}).Error("failed to process kafka message")
			continue
		}

		if err := reader.CommitMessages(ctx, msg); err != nil && !errors.Is(err, context.Canceled) {
			log.WithError(err).WithFields(logrus.Fields{
				"topic":     topic,
				"partition": msg.Partition,
				"offset":    msg.Offset,
			}).Warn("failed to commit kafka message")
		}
	}
}
