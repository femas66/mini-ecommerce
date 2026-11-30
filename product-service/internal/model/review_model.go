package model

import "time"

// CreateReviewRequest represents a customer's request to submit a product review.
type CreateReviewRequest struct {
	Rating      int    `json:"rating" validate:"required,min=1,max=5"`
	Description string `json:"description" validate:"required,min=3,max=2000"`
}

// UpdateReviewRequest represents a customer's request to update their product review.
type UpdateReviewRequest struct {
	Rating      *int    `json:"rating" validate:"omitempty,min=1,max=5"`
	Description *string `json:"description" validate:"omitempty,min=3,max=2000"`
}

// ListReviewsQuery captures pagination query params for product reviews.
type ListReviewsQuery struct {
	Page int `query:"page"`
	Size int `query:"size"`
}

// ReviewResponse represents a customer product review containing rating, date, and description.
type ReviewResponse struct {
	ID          string    `json:"id"`
	ProductID   string    `json:"product_id"`
	UserID      string    `json:"user_id"`
	Rating      int       `json:"rating"`
	Description string    `json:"description"`
	ReviewedAt  time.Time `json:"reviewed_at"`
}
