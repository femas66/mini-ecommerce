package usecase

import (
	"context"
	"errors"
	"strings"

	"github.com/femas66/auth-service/internal/entity"
	"github.com/femas66/auth-service/internal/gateway/messaging"
	"github.com/femas66/auth-service/internal/model"
	"github.com/femas66/auth-service/internal/model/converter"
	"github.com/femas66/auth-service/internal/repository"
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	pkgvalidator "github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AuthUseCase handles registration, login, JWT refresh, logout, and profile operations.
type AuthUseCase struct {
	DB              *gorm.DB
	Log             *logrus.Logger
	Validate        *validator.Validate
	UserRepository  *repository.UserRepository
	TokenRepository *repository.TokenRepository
	JWTManager      *jwt.Manager
	UserProducer    *messaging.UserProducer
}

// NewAuthUseCase constructs an AuthUseCase.
func NewAuthUseCase(
	db *gorm.DB,
	logger *logrus.Logger,
	validate *validator.Validate,
	userRepository *repository.UserRepository,
	tokenRepository *repository.TokenRepository,
	jwtManager *jwt.Manager,
	userProducer *messaging.UserProducer,
) *AuthUseCase {
	return &AuthUseCase{
		DB:              db,
		Log:             logger,
		Validate:        validate,
		UserRepository:  userRepository,
		TokenRepository: tokenRepository,
		JWTManager:      jwtManager,
		UserProducer:    userProducer,
	}
}

func (c *AuthUseCase) Register(ctx context.Context, request *model.RegisterRequest) (*model.AuthResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	request.Email = normalizeEmail(request.Email)
	request.Name = strings.TrimSpace(request.Name)

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid register request body : %+v", err)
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

	user := &entity.User{
		ID:           uuid.New(),
		Email:        request.Email,
		Name:         request.Name,
		PasswordHash: string(hash),
		Role:         jwt.RoleMember,
		IsActive:     true,
	}

	if err := c.UserRepository.Create(tx, user); err != nil {
		c.Log.Warnf("Failed create registered user : %+v", err)
		if isDuplicateKeyError(err) {
			return nil, fiber.NewError(fiber.StatusConflict, "email is already registered")
		}
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	authResp, err := c.issueTokens(ctx, user)
	if err != nil {
		return nil, err
	}

	if c.UserProducer != nil {
		c.UserProducer.SendUserEvent(ctx, model.EventTypeUserRegistered, user)
	}

	return authResp, nil
}

func (c *AuthUseCase) Login(ctx context.Context, request *model.LoginRequest) (*model.AuthResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	request.Email = normalizeEmail(request.Email)

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid login request body : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	user := new(entity.User)
	if err := c.UserRepository.FindByEmail(tx, user, request.Email); err != nil {
		c.Log.Warnf("Failed find user by email : %+v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid email or password")
		}
		return nil, fiber.ErrInternalServerError
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(request.Password)); err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid email or password")
	}

	if !user.IsActive {
		return nil, fiber.NewError(fiber.StatusForbidden, "user account is inactive")
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	return c.issueTokens(ctx, user)
}

func (c *AuthUseCase) RefreshToken(ctx context.Context, request *model.RefreshTokenRequest) (*model.AuthResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid refresh request body : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	claims, err := c.JWTManager.VerifyRefreshToken(request.RefreshToken)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid or expired refresh token")
	}

	storedUserID, err := c.TokenRepository.ConsumeRefreshToken(ctx, claims.ID)
	if err != nil {
		if errors.Is(err, repository.ErrRefreshTokenNotFound) {
			return nil, fiber.NewError(fiber.StatusUnauthorized, "refresh token has been revoked or already used")
		}
		c.Log.Warnf("Failed consume refresh token : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if storedUserID != claims.UserID {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "refresh token subject mismatch")
	}

	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid user id in refresh token")
	}

	user := new(entity.User)
	if err := c.UserRepository.FindById(tx, user, userID); err != nil {
		c.Log.Warnf("Failed find user during refresh : %+v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusUnauthorized, "user no longer exists")
		}
		return nil, fiber.ErrInternalServerError
	}

	if !user.IsActive {
		return nil, fiber.NewError(fiber.StatusForbidden, "user account is inactive")
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit transaction : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	return c.issueTokens(ctx, user)
}

func (c *AuthUseCase) Logout(ctx context.Context, request *model.LogoutRequest) error {
	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid logout request body : %+v", err)
		return fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	claims, err := c.JWTManager.VerifyRefreshToken(request.RefreshToken)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid or expired refresh token")
	}

	if err := c.TokenRepository.RevokeRefreshToken(ctx, claims.UserID, claims.ID); err != nil {
		c.Log.Warnf("Failed revoke refresh token : %+v", err)
		return fiber.ErrInternalServerError
	}

	return nil
}

func (c *AuthUseCase) GetProfile(ctx context.Context, userID string) (*model.UserResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	parsedID, err := uuid.Parse(userID)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid user id")
	}

	user := new(entity.User)
	if err := c.UserRepository.FindById(tx, user, parsedID); err != nil {
		c.Log.Warnf("Failed find user profile : %+v", err)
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

func (c *AuthUseCase) issueTokens(ctx context.Context, user *entity.User) (*model.AuthResponse, error) {
	pair, err := c.JWTManager.GenerateTokenPair(user.ID.String(), user.Email, user.Role)
	if err != nil {
		c.Log.Warnf("Failed generate token pair : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if err := c.TokenRepository.StoreRefreshToken(ctx, user.ID.String(), pair.RefreshJTI, c.JWTManager.RefreshTTL()); err != nil {
		c.Log.Warnf("Failed store refresh token : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	return &model.AuthResponse{
		User:         converter.ToUserResponse(user),
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		TokenType:    pair.TokenType,
		ExpiresIn:    pair.ExpiresIn,
	}, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func isDuplicateKeyError(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate key") || strings.Contains(msg, "unique constraint") || strings.Contains(msg, "23505")
}
