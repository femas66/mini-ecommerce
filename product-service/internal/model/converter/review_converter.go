package converter

import (
	"github.com/femas66/product-service/internal/entity"
	"github.com/femas66/product-service/internal/model"
)

// ToReviewResponse converts a Review entity into a ReviewResponse DTO.
func ToReviewResponse(r *entity.Review) model.ReviewResponse {
	if r == nil {
		return model.ReviewResponse{}
	}
	return model.ReviewResponse{
		ID:          r.ID.String(),
		ProductID:   r.ProductID.String(),
		UserID:      r.UserID.String(),
		Rating:      r.Rating,
		Description: r.Description,
		ReviewedAt:  r.ReviewedAt,
	}
}

// ToReviewResponses converts a slice of Review entities into ReviewResponse DTOs.
func ToReviewResponses(reviews []entity.Review) []model.ReviewResponse {
	res := make([]model.ReviewResponse, 0, len(reviews))
	for i := range reviews {
		res = append(res, ToReviewResponse(&reviews[i]))
	}
	return res
}
