package usecase

import (
	"context"

	"github.com/femas66/auth-service/internal/entity"
	"github.com/femas66/auth-service/internal/model"
	"github.com/femas66/auth-service/internal/model/converter"
	"github.com/femas66/auth-service/internal/repository"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type ExampleUseCase struct {
	DB                *gorm.DB
	Log               *logrus.Logger
	Validate          *validator.Validate
	ExampleRepository *repository.ExampleRepository
	// UserProducer   *messaging.UserProducer
}

func NewExampleUseCase(db *gorm.DB, logger *logrus.Logger, validate *validator.Validate,
	exampleRepository *repository.ExampleRepository) *ExampleUseCase {
	return &ExampleUseCase{
		DB:                db,
		Log:               logger,
		Validate:          validate,
		ExampleRepository: exampleRepository,
		// UserProducer:   userProducer,
	}
}

func (c *ExampleUseCase) FindByToken(ctx context.Context, request *model.FindByTokenExampleRequest) (*model.UserResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	err := c.Validate.Struct(request)
	if err != nil {
		c.Log.Warnf("Invalid request body : %+v", err)
		return nil, fiber.ErrBadRequest
	}

	user := new(entity.User)
	if err := c.ExampleRepository.FindByToken(tx, user, request.Token); err != nil {
		c.Log.Warnf("Failed find user by token : %+v", err)
		return nil, fiber.ErrNotFound
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	response := converter.ToUserResponse(user)
	return &response, nil
}
