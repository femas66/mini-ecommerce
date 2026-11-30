package model

import (
	"time"

	"github.com/femas66/mini-ecommerce/pkg/upload"
)

// CreateProductRequest captures product fields (multipart form) and validated image payload.
type CreateProductRequest struct {
	SellerID    string                 `validate:"required,uuid4"`
	Name        string                 `validate:"required,min=2,max=200"`
	Description string                 `validate:"required,min=5,max=5000"`
	Price       int64                  `validate:"required,gt=0"`
	Image       *upload.ValidatedImage `validate:"required"`
}

// UpdateProductRequest captures optional fields for updating a product.
type UpdateProductRequest struct {
	Name        *string                `validate:"omitempty,min=2,max=200"`
	Description *string                `validate:"omitempty,min=5,max=5000"`
	Price       *int64                 `validate:"omitempty,gt=0"`
	Image       *upload.ValidatedImage `validate:"omitempty"`
}

// ListProductsQuery captures pagination and filter query parameters for listing products.
type ListProductsQuery struct {
	Page     int    `query:"page"`
	Size     int    `query:"size"`
	Search   string `query:"search"`
	MinPrice *int64 `query:"min_price" validate:"omitempty,gte=0"`
	MaxPrice *int64 `query:"max_price" validate:"omitempty,gte=0"`
}

// ProductResponse represents the public product DTO.
type ProductResponse struct {
	ID            string    `json:"id"`
	SellerID      string    `json:"seller_id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Price         int64     `json:"price"`
	ImageURL      string    `json:"image_url"`
	AverageRating float64   `json:"average_rating"`
	ReviewCount   int64     `json:"review_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
