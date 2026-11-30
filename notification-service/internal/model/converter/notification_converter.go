package converter

import (
	"github.com/femas66/notification-service/internal/entity"
	"github.com/femas66/notification-service/internal/model"
)

// ToNotificationResponse converts a Notification entity into a NotificationResponse DTO.
func ToNotificationResponse(n *entity.Notification) model.NotificationResponse {
	if n == nil {
		return model.NotificationResponse{}
	}
	return model.NotificationResponse{
		ID:             n.ID.String(),
		UserID:         n.UserID.String(),
		RecipientEmail: n.RecipientEmail,
		Channel:        n.Channel,
		Type:           n.Type,
		Title:          n.Title,
		Message:        n.Message,
		ReferenceID:    n.ReferenceID,
		Status:         n.Status,
		IsRead:         n.IsRead,
		ReadAt:         n.ReadAt,
		SentAt:         n.SentAt,
		CreatedAt:      n.CreatedAt,
	}
}

// ToNotificationResponses converts a slice of Notification entities to DTOs.
func ToNotificationResponses(list []entity.Notification) []model.NotificationResponse {
	res := make([]model.NotificationResponse, 0, len(list))
	for i := range list {
		res = append(res, ToNotificationResponse(&list[i]))
	}
	return res
}
