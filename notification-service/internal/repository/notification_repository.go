package repository

import (
	"strings"
	"time"

	"github.com/femas66/notification-service/internal/entity"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// NotificationListFilter holds pagination and filter parameters for querying notifications.
type NotificationListFilter struct {
	Page    int
	Size    int
	UserID  string
	Channel string
	Type    string
	Status  string
	IsRead  *bool
}

// NotificationRepository handles Notification persistence.
type NotificationRepository struct {
	Repository[entity.Notification]
	Log *logrus.Logger
}

// NewNotificationRepository constructs a NotificationRepository.
func NewNotificationRepository(log *logrus.Logger) *NotificationRepository {
	return &NotificationRepository{Log: log}
}

// ExistsBySourceEventAndChannel checks idempotency for Kafka-triggered notifications.
func (r *NotificationRepository) ExistsBySourceEventAndChannel(db *gorm.DB, sourceEventID, channel string) (bool, error) {
	if sourceEventID == "" {
		return false, nil
	}
	var total int64
	err := db.Model(new(entity.Notification)).
		Where("source_event_id = ? AND channel = ?", sourceEventID, channel).
		Count(&total).Error
	return total > 0, err
}

// Search queries paginated notifications with optional filters.
func (r *NotificationRepository) Search(db *gorm.DB, filter *NotificationListFilter) ([]entity.Notification, int64, error) {
	var list []entity.Notification
	if err := r.filterQuery(db, filter).
		Order("created_at DESC").
		Offset((filter.Page - 1) * filter.Size).
		Limit(filter.Size).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}

	var total int64
	if err := r.filterQuery(db, filter).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	return list, total, nil
}

// CountUnreadInApp counts unread in-app notifications for a user.
func (r *NotificationRepository) CountUnreadInApp(db *gorm.DB, userID uuid.UUID) (int64, error) {
	var total int64
	err := db.Model(new(entity.Notification)).
		Where("user_id = ? AND channel = ? AND is_read = ?", userID, entity.ChannelInApp, false).
		Count(&total).Error
	return total, err
}

// MarkAllRead marks all unread in-app notifications of a user as read.
func (r *NotificationRepository) MarkAllRead(db *gorm.DB, userID uuid.UUID, readAt time.Time) error {
	return db.Model(new(entity.Notification)).
		Where("user_id = ? AND channel = ? AND is_read = ?", userID, entity.ChannelInApp, false).
		Updates(map[string]any{
			"is_read": true,
			"read_at": readAt,
		}).Error
}

func (r *NotificationRepository) filterQuery(db *gorm.DB, filter *NotificationListFilter) *gorm.DB {
	query := db.Model(new(entity.Notification))
	if filter == nil {
		return query
	}
	if strings.TrimSpace(filter.UserID) != "" {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if strings.TrimSpace(filter.Channel) != "" {
		query = query.Where("channel = ?", filter.Channel)
	}
	if strings.TrimSpace(filter.Type) != "" {
		query = query.Where("type = ?", filter.Type)
	}
	if strings.TrimSpace(filter.Status) != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.IsRead != nil {
		query = query.Where("is_read = ?", *filter.IsRead)
	}
	return query
}
