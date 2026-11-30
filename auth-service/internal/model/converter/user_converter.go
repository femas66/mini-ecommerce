package converter

import (
	"github.com/femas66/auth-service/internal/entity"
	"github.com/femas66/auth-service/internal/model"
)

// ToUserResponse converts a User entity to a sanitized UserResponse DTO.
func ToUserResponse(user *entity.User) model.UserResponse {
	if user == nil {
		return model.UserResponse{}
	}
	return model.UserResponse{
		ID:        user.ID.String(),
		Email:     user.Email,
		Name:      user.Name,
		Role:      user.Role,
		IsActive:  user.IsActive,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}
