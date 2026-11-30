package model

import "time"

const (
	EventTypeUserRegistered = "user.registered"
	EventTypeUserCreated    = "user.created"
	EventTypeUserUpdated    = "user.updated"
	EventTypeUserDeleted    = "user.deleted"
)

// UserEvent represents a Kafka domain event emitted on user lifecycle changes.
type UserEvent struct {
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	UserID     string    `json:"user_id"`
	Email      string    `json:"email"`
	Name       string    `json:"name"`
	Role       string    `json:"role"`
	IsActive   bool      `json:"is_active"`
	OccurredAt time.Time `json:"occurred_at"`
}

// GetId returns the aggregate user identifier for Kafka partitioning.
func (e *UserEvent) GetId() string {
	return e.UserID
}
