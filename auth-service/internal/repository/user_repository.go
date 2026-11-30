package repository

import (
	"strings"

	"github.com/femas66/auth-service/internal/entity"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// UserListFilter holds pagination and filter options for listing users.
type UserListFilter struct {
	Page   int
	Size   int
	Search string
	Role   string
}

// UserRepository handles User persistence using the generic Repository[entity.User] base.
type UserRepository struct {
	Repository[entity.User]
	Log *logrus.Logger
}

// NewUserRepository constructs a UserRepository.
func NewUserRepository(log *logrus.Logger) *UserRepository {
	return &UserRepository{
		Log: log,
	}
}

// FindByEmail finds a user by email address into the supplied entity pointer.
func (r *UserRepository) FindByEmail(db *gorm.DB, user *entity.User, email string) error {
	return db.Where("email = ?", email).First(user).Error
}

// CountByEmail counts non-deleted users with the given email address.
func (r *UserRepository) CountByEmail(db *gorm.DB, email string) (int64, error) {
	var total int64
	err := db.Model(new(entity.User)).Where("email = ?", email).Count(&total).Error
	return total, err
}

// CountByEmailExcludingID counts other users holding the given email address.
func (r *UserRepository) CountByEmailExcludingID(db *gorm.DB, email string, excludeID any) (int64, error) {
	var total int64
	err := db.Model(new(entity.User)).Where("email = ? AND id <> ?", email, excludeID).Count(&total).Error
	return total, err
}

// Search queries paginated users with optional role and name/email search filters.
func (r *UserRepository) Search(db *gorm.DB, filter *UserListFilter) ([]entity.User, int64, error) {
	var users []entity.User
	if err := r.filterQuery(db, filter).
		Order("created_at DESC").
		Offset((filter.Page - 1) * filter.Size).
		Limit(filter.Size).
		Find(&users).Error; err != nil {
		return nil, 0, err
	}

	var total int64
	if err := r.filterQuery(db, filter).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

func (r *UserRepository) filterQuery(db *gorm.DB, filter *UserListFilter) *gorm.DB {
	query := db.Model(new(entity.User))
	if filter == nil {
		return query
	}
	if filter.Role != "" {
		query = query.Where("role = ?", filter.Role)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		likePattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(email) LIKE ?", likePattern, likePattern)
	}
	return query
}
