package logger

import (
	"os"
	"strings"

	"github.com/sirupsen/logrus"
)

type serviceHook struct {
	serviceName string
}

func (h serviceHook) Levels() []logrus.Level {
	return logrus.AllLevels
}

func (h serviceHook) Fire(entry *logrus.Entry) error {
	if _, exists := entry.Data["service"]; !exists && h.serviceName != "" {
		entry.Data["service"] = h.serviceName
	}
	return nil
}

// New creates a configured *logrus.Logger instance for a microservice.
func New(serviceName, level, env string) *logrus.Logger {
	log := logrus.New()
	log.SetOutput(os.Stdout)

	parsedLevel, err := logrus.ParseLevel(strings.ToLower(strings.TrimSpace(level)))
	if err != nil {
		parsedLevel = logrus.InfoLevel
	}
	log.SetLevel(parsedLevel)

	if strings.EqualFold(env, "production") || strings.EqualFold(env, "prod") {
		log.SetFormatter(&logrus.JSONFormatter{
			TimestampFormat: "2006-01-02T15:04:05.000Z07:00",
		})
	} else {
		log.SetFormatter(&logrus.TextFormatter{
			FullTimestamp:   true,
			TimestampFormat: "2006-01-02 15:04:05",
		})
	}

	if serviceName != "" {
		log.AddHook(serviceHook{serviceName: serviceName})
	}

	return log
}
