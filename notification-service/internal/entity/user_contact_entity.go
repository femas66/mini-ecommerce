package entity

import "time"

// UserContact stores user email & name synced from auth-service events.
type UserContact struct {
	UserID    string    `gorm:"type:uuid;primaryKey"`
	Email     string    `gorm:"type:varchar(255);not null;index"`
	Name      string    `gorm:"type:varchar(150);not null"`
	Role      string    `gorm:"type:varchar(20);not null"`
	IsActive  bool      `gorm:"not null;default:true"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (UserContact) TableName() string {
	return "user_contacts"
}
