package repository

import (
	"github.com/femas66/auth-service/internal/entity"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type ExampleRepository struct {
	Repository[entity.User]
	Log *logrus.Logger
}

func NewExampleRepository(log *logrus.Logger) *ExampleRepository {
	return &ExampleRepository{
		Log: log,
	}
}

func (r *ExampleRepository) FindByToken(db *gorm.DB, user *entity.User, token string) error {
	return db.Where("token = ?", token).First(user).Error
}

func (r *ExampleRepository) Create(db *gorm.DB, user *entity.User) error {
	return db.Create(user).Error
}

func (r *ExampleRepository) FindAll(db *gorm.DB) ([]entity.User, error) {
	var users []entity.User
	if err := db.Find(users).Error; err != nil {
		return nil, err
	}
	return users, nil
}
