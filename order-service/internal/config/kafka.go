package config

import (
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// NewKafkaWriter initializes a Kafka writer when Kafka is enabled.
func NewKafkaWriter(cfg KafkaConfig) *kafka.Writer {
	if !cfg.Enabled {
		return nil
	}

	brokers := cfg.BrokerList()
	if len(brokers) == 0 || cfg.OrderTopic == "" {
		return nil
	}

	return &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        cfg.OrderTopic,
		Balancer:     &kafka.LeastBytes{},
		BatchTimeout: 10 * time.Millisecond,
		RequiredAcks: kafka.RequireOne,
	}
}

// NewKafkaConsumerGroup initializes a Kafka reader configured as a consumer group for the given topic.
func NewKafkaConsumerGroup(cfg KafkaConfig, topic string, log *logrus.Logger) *kafka.Reader {
	if !cfg.Enabled {
		return nil
	}

	brokers := cfg.BrokerList()
	if topic == "" {
		topic = cfg.ProductTopic
	}
	if len(brokers) == 0 || topic == "" {
		return nil
	}

	groupID := cfg.ConsumerGroup
	if groupID == "" {
		groupID = "order-service-worker"
	}

	log.WithFields(logrus.Fields{
		"brokers":  brokers,
		"topic":    topic,
		"group_id": groupID,
	}).Info("initializing kafka consumer group")

	return kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		GroupID:        groupID,
		Topic:          topic,
		MinBytes:       1e3,
		MaxBytes:       10e6,
		CommitInterval: time.Second,
	})
}
