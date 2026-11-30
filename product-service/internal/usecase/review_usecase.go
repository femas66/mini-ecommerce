package usecase

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/jwt"
	pkgvalidator "github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/product-service/internal/entity"
	"github.com/femas66/product-service/internal/gateway/messaging"
	"github.com/femas66/product-service/internal/gateway/order"
	"github.com/femas66/product-service/internal/model"
	"github.com/femas66/product-service/internal/model/converter"
	"github.com/femas66/product-service/internal/repository"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// ReviewUseCase manages verified customer product reviews and ratings.
type ReviewUseCase struct {
	DB                 *gorm.DB
	Log                *logrus.Logger
	Validate           *validator.Validate
	ProductRepository  *repository.ProductRepository
	ReviewRepository   *repository.ReviewRepository
	PurchaseRepository *repository.PurchaseRecordRepository
	CacheRepository    *repository.ProductCacheRepository
	OrderGateway       *order.OrderGateway
	ProductProducer    *messaging.ProductProducer
}

// NewReviewUseCase constructs a ReviewUseCase.
func NewReviewUseCase(
	db *gorm.DB,
	logger *logrus.Logger,
	validate *validator.Validate,
	productRepository *repository.ProductRepository,
	reviewRepository *repository.ReviewRepository,
	purchaseRepository *repository.PurchaseRecordRepository,
	cacheRepository *repository.ProductCacheRepository,
	orderGateway *order.OrderGateway,
	productProducer *messaging.ProductProducer,
) *ReviewUseCase {
	return &ReviewUseCase{
		DB:                 db,
		Log:                logger,
		Validate:           validate,
		ProductRepository:  productRepository,
		ReviewRepository:   reviewRepository,
		PurchaseRepository: purchaseRepository,
		CacheRepository:    cacheRepository,
		OrderGateway:       orderGateway,
		ProductProducer:    productProducer,
	}
}

func (c *ReviewUseCase) Create(ctx context.Context, productIDStr, userIDStr string, request *model.CreateReviewRequest) (*model.ReviewResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	productID, err := uuid.Parse(productIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid product id format")
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid user id")
	}

	request.Description = strings.TrimSpace(request.Description)
	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid create review request : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	product := new(entity.Product)
	if err := c.ProductRepository.FindById(tx, product, productID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "product not found")
		}
		c.Log.Warnf("Failed find product for review : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	// Verify customer has purchased the product (local synced records first, then gRPC fallback to order-service).
	purchased, err := c.ensureUserPurchased(ctx, tx, userID, productID)
	if err != nil {
		c.Log.Warnf("Failed verify purchase : %+v", err)
		return nil, fiber.ErrInternalServerError
	}
	if !purchased {
		return nil, fiber.NewError(fiber.StatusForbidden, "you must purchase this product before leaving a review")
	}

	existingCount, err := c.ReviewRepository.CountByProductAndUser(tx, productID, userID)
	if err != nil {
		c.Log.Warnf("Failed check existing review : %+v", err)
		return nil, fiber.ErrInternalServerError
	}
	if existingCount > 0 {
		return nil, fiber.NewError(fiber.StatusConflict, "you have already reviewed this product")
	}

	review := &entity.Review{
		ID:          uuid.New(),
		ProductID:   productID,
		UserID:      userID,
		Rating:      request.Rating,
		Description: request.Description,
		ReviewedAt:  time.Now().UTC(),
	}

	if err := c.ReviewRepository.Create(tx, review); err != nil {
		c.Log.Warnf("Failed create review : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if err := c.refreshProductStats(tx, product); err != nil {
		c.Log.Warnf("Failed update product rating stats : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit create review tx : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	c.CacheRepository.Delete(ctx, product.ID.String())
	if c.ProductProducer != nil {
		c.ProductProducer.SendProductEvent(ctx, model.EventTypeProductReviewed, product)
	}

	res := converter.ToReviewResponse(review)
	return &res, nil
}

func (c *ReviewUseCase) ListByProduct(ctx context.Context, productIDStr string, query *model.ListReviewsQuery) ([]model.ReviewResponse, *model.PageMetadata, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	productID, err := uuid.Parse(productIDStr)
	if err != nil {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, "invalid product id format")
	}

	if query.Page < 1 {
		query.Page = 1
	}
	if query.Size < 1 {
		query.Size = 10
	}
	if query.Size > 100 {
		query.Size = 100
	}

	product := new(entity.Product)
	if err := c.ProductRepository.FindById(tx, product, productID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, fiber.NewError(fiber.StatusNotFound, "product not found")
		}
		return nil, nil, fiber.ErrInternalServerError
	}

	reviews, total, err := c.ReviewRepository.ListByProduct(tx, productID, query.Page, query.Size)
	if err != nil {
		c.Log.Warnf("Failed list reviews : %+v", err)
		return nil, nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit list reviews tx : %+v", err)
		return nil, nil, fiber.ErrInternalServerError
	}

	paging := &model.PageMetadata{
		Page:      query.Page,
		Size:      query.Size,
		TotalItem: total,
		TotalPage: int64(math.Ceil(float64(total) / float64(query.Size))),
	}

	return converter.ToReviewResponses(reviews), paging, nil
}

func (c *ReviewUseCase) Update(ctx context.Context, productIDStr, reviewIDStr, userIDStr string, request *model.UpdateReviewRequest) (*model.ReviewResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	productID, err := uuid.Parse(productIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid product id format")
	}
	reviewID, err := uuid.Parse(reviewIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid review id format")
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid user id")
	}

	if request.Description != nil {
		trimmed := strings.TrimSpace(*request.Description)
		request.Description = &trimmed
	}
	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid update review request : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	review := new(entity.Review)
	if err := c.ReviewRepository.FindById(tx, review, reviewID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "review not found")
		}
		return nil, fiber.ErrInternalServerError
	}
	if review.ProductID != productID {
		return nil, fiber.NewError(fiber.StatusNotFound, "review not found for this product")
	}
	if review.UserID != userID {
		return nil, fiber.NewError(fiber.StatusForbidden, "you can only update your own review")
	}

	if request.Rating != nil {
		review.Rating = *request.Rating
	}
	if request.Description != nil {
		review.Description = *request.Description
	}
	review.ReviewedAt = time.Now().UTC()

	if err := c.ReviewRepository.Update(tx, review); err != nil {
		c.Log.Warnf("Failed update review : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	product := new(entity.Product)
	if err := c.ProductRepository.FindById(tx, product, productID); err == nil {
		if err := c.refreshProductStats(tx, product); err != nil {
			c.Log.Warnf("Failed refresh product rating stats : %+v", err)
			return nil, fiber.ErrInternalServerError
		}
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit update review tx : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	c.CacheRepository.Delete(ctx, productID.String())
	res := converter.ToReviewResponse(review)
	return &res, nil
}

func (c *ReviewUseCase) Delete(ctx context.Context, productIDStr, reviewIDStr, actorIDStr, actorRole string) error {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	productID, err := uuid.Parse(productIDStr)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid product id format")
	}
	reviewID, err := uuid.Parse(reviewIDStr)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid review id format")
	}
	actorID, err := uuid.Parse(actorIDStr)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid user id")
	}

	review := new(entity.Review)
	if err := c.ReviewRepository.FindById(tx, review, reviewID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fiber.NewError(fiber.StatusNotFound, "review not found")
		}
		return fiber.ErrInternalServerError
	}
	if review.ProductID != productID {
		return fiber.NewError(fiber.StatusNotFound, "review not found for this product")
	}
	if review.UserID != actorID && actorRole != jwt.RoleAdmin {
		return fiber.NewError(fiber.StatusForbidden, "insufficient permissions to delete this review")
	}

	if err := c.ReviewRepository.Delete(tx, review); err != nil {
		c.Log.Warnf("Failed delete review : %+v", err)
		return fiber.ErrInternalServerError
	}

	product := new(entity.Product)
	if err := c.ProductRepository.FindById(tx, product, productID); err == nil {
		if err := c.refreshProductStats(tx, product); err != nil {
			c.Log.Warnf("Failed refresh product rating stats : %+v", err)
			return fiber.ErrInternalServerError
		}
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit delete review tx : %+v", err)
		return fiber.ErrInternalServerError
	}

	c.CacheRepository.Delete(ctx, productID.String())
	return nil
}

func (c *ReviewUseCase) ensureUserPurchased(ctx context.Context, tx *gorm.DB, userID, productID uuid.UUID) (bool, error) {
	purchased, err := c.PurchaseRepository.HasPurchased(tx, userID, productID)
	if err != nil {
		return false, err
	}
	if purchased {
		return true, nil
	}

	if c.OrderGateway == nil || c.OrderGateway.Client == nil {
		return false, nil
	}

	remotePurchased, orderID, purchasedAt, err := c.OrderGateway.HasUserPurchasedProduct(ctx, userID.String(), productID.String())
	if err != nil || !remotePurchased {
		return false, nil
	}

	if orderID == "" {
		orderID = "grpc-" + uuid.NewString()
	}
	if purchasedAt.IsZero() {
		purchasedAt = time.Now().UTC()
	}

	// Cache verified purchase locally for resilience.
	if err := c.PurchaseRepository.Upsert(tx, &entity.PurchaseRecord{
		ID:          uuid.New(),
		UserID:      userID,
		ProductID:   productID,
		OrderID:     orderID,
		PurchasedAt: purchasedAt,
	}); err != nil {
		c.Log.WithError(err).Warn("failed caching verified purchase record")
	}

	return true, nil
}

func (c *ReviewUseCase) refreshProductStats(tx *gorm.DB, product *entity.Product) error {
	avg, count, err := c.ReviewRepository.CalculateStats(tx, product.ID)
	if err != nil {
		return err
	}
	product.AverageRating = math.Round(avg*100) / 100
	product.ReviewCount = count
	return c.ProductRepository.UpdateRatingStats(tx, product.ID, product.AverageRating, product.ReviewCount)
}
