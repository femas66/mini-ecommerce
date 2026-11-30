package model

import "time"

// SendNotificationRequest represents an admin request to dispatch a notification.
type SendNotificationRequest struct {
	UserID         string `json:"user_id" validate:"required,uuid4"`
	RecipientEmail string `json:"recipient_email" validate:"omitempty,email"`
	Channel        string `json:"channel" validate:"required,oneof=in_app email"`
	Type           string `json:"type" validate:"omitempty,min=2,max=50"`
	Title          string `json:"title" validate:"required,min=2,max=255"`
	Message        string `json:"message" validate:"required,min=2,max=4000"`
	ReferenceID    string `json:"reference_id" validate:"omitempty,max=100"`
}

// ListNotificationsQuery captures pagination and filtering parameters.
type ListNotificationsQuery struct {
	Page    int    `query:"page"`
	Size    int    `query:"size"`
	UserID  string `query:"user_id" validate:"omitempty,uuid4"`
	Channel string `query:"channel" validate:"omitempty,oneof=in_app email"`
	Type    string `query:"type" validate:"omitempty,max=50"`
	Status  string `query:"status" validate:"omitempty,oneof=pending sent failed"`
	IsRead  *bool  `query:"is_read"`
}

// UnreadCountResponse represents the user's unread in-app notification badge count.
type UnreadCountResponse struct {
	UnreadCount int64 `json:"unread_count"`
}

// NotificationResponse represents a notification DTO returned by HTTP APIs.
type NotificationResponse struct {
	ID             string     `json:"id"`
	UserID         string     `json:"user_id"`
	RecipientEmail string     `json:"recipient_email,omitempty"`
	Channel        string     `json:"channel"`
	Type           string     `json:"type"`
	Title          string     `json:"title"`
	Message        string     `json:"message"`
	ReferenceID    string     `json:"reference_id,omitempty"`
	Status         string     `json:"status"`
	IsRead         bool       `json:"is_read"`
	ReadAt         *time.Time `json:"read_at,omitempty"`
	SentAt         *time.Time `json:"sent_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}
