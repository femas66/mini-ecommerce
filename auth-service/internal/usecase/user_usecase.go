package usecase

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/femas66/auth-service/internal/entity"
	"github.com/femas66/auth-service/internal/gateway/messaging"
	"github.com/femas66/auth-service/internal/model"
	"github.com/femas66/auth-service/internal/model/converter"
	"github.com/femas66/auth-service/internal/repository"
	pkgvalidator "github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// UserUseCase provides admin CRUD operations over system users.
type UserUseCase struct {
	DB              *gorm.DB
	Log             *logrus.Logger
	Validate        *validator.Validate
	UserRepository  *repository.UserRepository
	TokenRepository *repository.TokenRepository
	UserProducer    *messaging.UserProducer
}

// NewUserUseCase constructs a UserUseCase.
func NewUserUseCase(
	db *gorm.DB,
	logger *logrus.Logger,
	validate *validator.Validate,
	userRepository *repository.UserRepository,
	tokenRepository *repository.TokenRepository,
	userProducer *messaging.UserProducer,
) *UserUseCase {
	return &UserUseCase{
		DB:              db,
		Log:             logger,
		Validate:        validate,
		UserRepository:  userRepository,
		TokenRepository: tokenRepository,
		UserProducer:    userProducer,
	}
}

func (c *UserUseCase) CreateUser(ctx context.Context, request *model.CreateUserRequest) (*model.UserResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	request.Email = normalizeEmail(request.Email)
	request.Name = strings.TrimSpace(request.Name)
	request.Role = strings.ToLower(strings.TrimSpace(request.Role))

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid create user request : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	total, err := c.UserRepository.CountByEmail(tx, request.Email)
	if err != nil {
		c.Log.Warnf("Failed count user by email : %+v", err)
		return nil, fiber.ErrInternalServerError
	}
	if total > 0 {
		return nil, fiber.NewError(fiber.StatusConflict, "email is already registered")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(request.Password), bcrypt.DefaultCost)
	if err != nil {
		c.Log.Warnf("Failed hash password : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	isActive := true
	if request.IsActive != nil {
		isActive = *request.IsActive
	}

	user := &entity.User{
		ID:           uuid.New(),
		Email:        request.Email,
		Name:         request.Name,
		PasswordHash: string(hash),
		Role:         request.Role,
		IsActive:     isActive,
	}

	if err := c.UserRepository.Create(tx, user); err != nil {
		c.Log.Warnf("Failed create user : %+v", err)
		if isDuplicateKeyError(err) {
			return nil, fiber.NewError(fiber.StatusConflict, "email is already registered")
		}
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if c.UserProducer != nil {
		c.UserProducer.SendUserEvent(ctx, model.EventTypeUserCreated, user)
	}

	resp := converter.ToUserResponse(user)
	return &resp, nil
}

func (c *UserUseCase) ListUsers(ctx context.Context, query *model.ListUsersQuery) ([]model.UserResponse, *model.PageMetadata, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	query.Role = strings.ToLower(strings.TrimSpace(query.Role))
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Size < 1 {
		query.Size = 10
	}
	if query.Size > 100 {
		query.Size = 100
	}

	if err := c.Validate.Struct(query); err != nil {
		c.Log.Warnf("Invalid list users query : %+v", err)
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	users, total, err := c.UserRepository.Search(tx, &repository.UserListFilter{
		Page:   query.Page,
		Size:   query.Size,
		Search: query.Search,
		Role:   query.Role,
	})
	if err != nil {
		c.Log.Warnf("Failed search users : %+v", err)
		return nil, nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return nil, nil, fiber.ErrInternalServerError
	}

	paging := &model.PageMetadata{
		Page:      query.Page,
		Size:      query.Size,
		TotalItem: total,
		TotalPage: int64(math.Ceil(float64(total) / float64(query.Size))),
	}

	responses := make([]model.UserResponse, 0, len(users))
	for i := range users {
		responses = append(responses, converter.ToUserResponse(&users[i]))
	}

	return responses, paging, nil
}

func (c *UserUseCase) GetUserByID(ctx context.Context, id string) (*model.UserResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	userID, err := uuid.Parse(id)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid user id format")
	}

	user := new(entity.User)
	if err := c.UserRepository.FindById(tx, user, userID); err != nil {
		c.Log.Warnf("Failed find user by id : %+v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "user not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	resp := converter.ToUserResponse(user)
	return &resp, nil
}

func (c *UserUseCase) UpdateUser(ctx context.Context, actorID, targetID string, request *model.UpdateUserRequest) (*model.UserResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	userID, err := uuid.Parse(targetID)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid user id format")
	}

	if request.Email != nil {
		normalized := normalizeEmail(*request.Email)
		request.Email = &normalized
	}
	if request.Name != nil {
		trimmed := strings.TrimSpace(*request.Name)
		request.Name = &trimmed
	}
	if request.Role != nil {
		normalizedRole := strings.ToLower(strings.TrimSpace(*request.Role))
		request.Role = &normalizedRole
	}

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid update user request : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	user := new(entity.User)
	if err := c.UserRepository.FindById(tx, user, userID); err != nil {
		c.Log.Warnf("Failed find user for update : %+v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "user not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	shouldRevokeTokens := false

	if request.Email != nil && *request.Email != user.Email {
		total, err := c.UserRepository.CountByEmailExcludingID(tx, *request.Email, user.ID)
		if err != nil {
			c.Log.Warnf("Failed check email uniqueness : %+v", err)
			return nil, fiber.ErrInternalServerError
		}
		if total > 0 {
			return nil, fiber.NewError(fiber.StatusConflict, "email is already registered")
		}
		user.Email = *request.Email
	}

	if request.Name != nil {
		user.Name = *request.Name
	}

	if request.Password != nil {
		hash, err := bcrypt.GenerateFromPassword([]byte(*request.Password), bcrypt.DefaultCost)
		if err != nil {
			c.Log.Warnf("Failed hash password : %+v", err)
			return nil, fiber.ErrInternalServerError
		}
		user.PasswordHash = string(hash)
		shouldRevokeTokens = true
	}

	if request.Role != nil && *request.Role != user.Role {
		if actorID == user.ID.String() {
			return nil, fiber.NewError(fiber.StatusBadRequest, "admin cannot change their own role")
		}
		user.Role = *request.Role
		shouldRevokeTokens = true
	}

	if request.IsActive != nil && *request.IsActive != user.IsActive {
		if actorID == user.ID.String() && !*request.IsActive {
			return nil, fiber.NewError(fiber.StatusBadRequest, "admin cannot deactivate their own account")
		}
		user.IsActive = *request.IsActive
		if !user.IsActive {
			shouldRevokeTokens = true
		}
	}

	if err := c.UserRepository.Update(tx, user); err != nil {
		c.Log.Warnf("Failed update user : %+v", err)
		if isDuplicateKeyError(err) {
			return nil, fiber.NewError(fiber.StatusConflict, "email is already registered")
		}
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if shouldRevokeTokens && c.TokenRepository != nil {
		if err := c.TokenRepository.RevokeAllUserTokens(ctx, user.ID.String()); err != nil {
			c.Log.WithError(err).WithField("user_id", user.ID.String()).Warn("revoke user tokens after update failed")
		}
	}

	if c.UserProducer != nil {
		c.UserProducer.SendUserEvent(ctx, model.EventTypeUserUpdated, user)
	}

	resp := converter.ToUserResponse(user)
	return &resp, nil
}

func (c *UserUseCase) DeleteUser(ctx context.Context, actorID, targetID string) error {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	userID, err := uuid.Parse(targetID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid user id format")
	}

	if actorID == userID.String() {
		return fiber.NewError(fiber.StatusBadRequest, "admin cannot delete their own account")
	}

	user := new(entity.User)
	if err := c.UserRepository.FindById(tx, user, userID); err != nil {
		c.Log.Warnf("Failed find user for delete : %+v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fiber.NewError(fiber.StatusNotFound, "user not found")
		}
		return fiber.ErrInternalServerError
	}

	if err := c.UserRepository.Delete(tx, user); err != nil {
		c.Log.Warnf("Failed delete user : %+v", err)
		return fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return fiber.ErrInternalServerError
	}

	if c.TokenRepository != nil {
		if err := c.TokenRepository.RevokeAllUserTokens(ctx, userID.String()); err != nil {
			c.Log.WithError(err).WithField("user_id", userID.String()).Warn("revoke user tokens after delete failed")
		}
	}

	if c.UserProducer != nil {
		c.UserProducer.SendUserEvent(ctx, model.EventTypeUserDeleted, user)
	}

	return nil
}
