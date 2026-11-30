package converter

import (
	"github.com/femas66/product-service/internal/entity"
	"github.com/femas66/product-service/internal/model"
)

// ToProductResponse converts a Product entity into a ProductResponse DTO.
func ToProductResponse(p *entity.Product) model.ProductResponse {
	if p == nil {
		return model.ProductResponse{}
	}
	return model.ProductResponse{
		ID:            p.ID.String(),
		SellerID:      p.SellerID.String(),
		Name:          p.Name,
		Description:   p.Description,
		Price:         p.Price,
		ImageURL:      p.ImageURL,
		AverageRating: p.AverageRating,
		ReviewCount:   p.ReviewCount,
		CreatedAt:     p.CreatedAt,
		UpdatedAt:     p.UpdatedAt,
	}
}

// ToProductResponses converts a slice of Product entities into ProductResponse DTOs.
func ToProductResponses(products []entity.Product) []model.ProductResponse {
	res := make([]model.ProductResponse, 0, len(products))
	for i := range products {
		res = append(res, ToProductResponse(&products[i]))
	}
	return res
}
