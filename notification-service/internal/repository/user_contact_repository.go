package repository

import (
	"github.com/femas66/notification-service/internal/entity"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UserContactRepository maintains user email/name contacts synced from auth-service.
type UserContactRepository struct {
	Repository[entity.UserContact]
	Log *logrus.Logger
}

// NewUserContactRepository constructs a UserContactRepository.
func NewUserContactRepository(log *logrus.Logger) *UserContactRepository {
	return &UserContactRepository{Log: log}
}

// Upsert inserts or updates a user contact by user_id.
func (r *UserContactRepository) Upsert(db *gorm.DB, contact *entity.UserContact) error {
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"email", "name", "role", "is_active", "updated_at"}),
	}).Create(contact).Error
}

// FindByUserID retrieves a user contact record.
func (r *UserContactRepository) FindByUserID(db *gorm.DB, contact *entity.UserContact, userID string) error {
	return db.Where("user_id = ?", userID).Take(contact).Error
}

// DeleteByUserID removes or deactivates a user contact record.
func (r *UserContactRepository) DeleteByUserID(db *gorm.DB, userID string) error {
	return db.Model(new(entity.UserContact)).
		Where("user_id = ?", userID).
		Update("is_active", false).Error
}
