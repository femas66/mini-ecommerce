package usecase

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/femas66/product-service/internal/entity"
	"github.com/femas66/product-service/internal/gateway/messaging"
	"github.com/femas66/product-service/internal/gateway/storage"
	"github.com/femas66/product-service/internal/model"
	"github.com/femas66/product-service/internal/model/converter"
	"github.com/femas66/product-service/internal/repository"
	pkgvalidator "github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// ProductUseCase handles product CRUD and query operations.
type ProductUseCase struct {
	DB                *gorm.DB
	Log               *logrus.Logger
	Validate          *validator.Validate
	ProductRepository *repository.ProductRepository
	CacheRepository   *repository.ProductCacheRepository
	ImageStorage      *storage.ImageStorage
	ProductProducer   *messaging.ProductProducer
}

// NewProductUseCase constructs a ProductUseCase.
func NewProductUseCase(
	db *gorm.DB,
	logger *logrus.Logger,
	validate *validator.Validate,
	productRepository *repository.ProductRepository,
	cacheRepository *repository.ProductCacheRepository,
	imageStorage *storage.ImageStorage,
	productProducer *messaging.ProductProducer,
) *ProductUseCase {
	return &ProductUseCase{
		DB:                db,
		Log:               logger,
		Validate:          validate,
		ProductRepository: productRepository,
		CacheRepository:   cacheRepository,
		ImageStorage:      imageStorage,
		ProductProducer:   productProducer,
	}
}

func (c *ProductUseCase) Create(ctx context.Context, request *model.CreateProductRequest) (*model.ProductResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid create product request : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	sellerID, err := uuid.Parse(request.SellerID)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid seller id")
	}

	imageURL, err := c.ImageStorage.Save(request.Image)
	if err != nil {
		c.Log.Warnf("Failed save product image : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	product := &entity.Product{
		ID:          uuid.New(),
		SellerID:    sellerID,
		Name:        request.Name,
		Description: request.Description,
		Price:       request.Price,
		ImageURL:    imageURL,
	}

	if err := c.ProductRepository.Create(tx, product); err != nil {
		c.ImageStorage.DeleteByURL(imageURL)
		c.Log.Warnf("Failed create product : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.ImageStorage.DeleteByURL(imageURL)
		c.Log.Warnf("Failed commit create product tx : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	res := converter.ToProductResponse(product)
	c.CacheRepository.Set(ctx, &res)
	if c.ProductProducer != nil {
		c.ProductProducer.SendProductEvent(ctx, model.EventTypeProductCreated, product)
	}

	return &res, nil
}

func (c *ProductUseCase) List(ctx context.Context, query *model.ListProductsQuery) ([]model.ProductResponse, *model.PageMetadata, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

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
		c.Log.Warnf("Invalid list products query : %+v", err)
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	if query.MinPrice != nil && query.MaxPrice != nil && *query.MinPrice > *query.MaxPrice {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, "min_price cannot be greater than max_price")
	}

	products, total, err := c.ProductRepository.Search(tx, &repository.ProductListFilter{
		Page:     query.Page,
		Size:     query.Size,
		Search:   query.Search,
		MinPrice: query.MinPrice,
		MaxPrice: query.MaxPrice,
	})
	if err != nil {
		c.Log.Warnf("Failed search products : %+v", err)
		return nil, nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit list products tx : %+v", err)
		return nil, nil, fiber.ErrInternalServerError
	}

	paging := &model.PageMetadata{
		Page:      query.Page,
		Size:      query.Size,
		TotalItem: total,
		TotalPage: int64(math.Ceil(float64(total) / float64(query.Size))),
	}

	return converter.ToProductResponses(products), paging, nil
}

func (c *ProductUseCase) GetByID(ctx context.Context, id string) (*model.ProductResponse, error) {
	productID, err := uuid.Parse(id)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid product id format")
	}

	if cached, ok := c.CacheRepository.Get(ctx, productID.String()); ok {
		return cached, nil
	}

	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	product := new(entity.Product)
	if err := c.ProductRepository.FindById(tx, product, productID); err != nil {
		c.Log.Warnf("Failed find product by id : %+v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "product not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit get product tx : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	res := converter.ToProductResponse(product)
	c.CacheRepository.Set(ctx, &res)
	return &res, nil
}

func (c *ProductUseCase) Update(ctx context.Context, id string, request *model.UpdateProductRequest) (*model.ProductResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	productID, err := uuid.Parse(id)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid product id format")
	}

	if request.Name != nil {
		trimmed := strings.TrimSpace(*request.Name)
		request.Name = &trimmed
	}
	if request.Description != nil {
		trimmed := strings.TrimSpace(*request.Description)
		request.Description = &trimmed
	}

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid update product request : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	product := new(entity.Product)
	if err := c.ProductRepository.FindById(tx, product, productID); err != nil {
		c.Log.Warnf("Failed find product for update : %+v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "product not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if request.Name != nil {
		product.Name = *request.Name
	}
	if request.Description != nil {
		product.Description = *request.Description
	}
	if request.Price != nil {
		product.Price = *request.Price
	}

	oldImageURL := product.ImageURL
	var newImageURL string
	if request.Image != nil {
		newImageURL, err = c.ImageStorage.Save(request.Image)
		if err != nil {
			c.Log.Warnf("Failed save updated product image : %+v", err)
			return nil, fiber.ErrInternalServerError
		}
		product.ImageURL = newImageURL
	}

	if err := c.ProductRepository.Update(tx, product); err != nil {
		if newImageURL != "" {
			c.ImageStorage.DeleteByURL(newImageURL)
		}
		c.Log.Warnf("Failed update product : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		if newImageURL != "" {
			c.ImageStorage.DeleteByURL(newImageURL)
		}
		c.Log.Warnf("Failed commit update product tx : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if newImageURL != "" && oldImageURL != "" && oldImageURL != newImageURL {
		c.ImageStorage.DeleteByURL(oldImageURL)
	}

	res := converter.ToProductResponse(product)
	c.CacheRepository.Set(ctx, &res)
	if c.ProductProducer != nil {
		c.ProductProducer.SendProductEvent(ctx, model.EventTypeProductUpdated, product)
	}

	return &res, nil
}

func (c *ProductUseCase) Delete(ctx context.Context, id string) error {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	productID, err := uuid.Parse(id)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid product id format")
	}

	product := new(entity.Product)
	if err := c.ProductRepository.FindById(tx, product, productID); err != nil {
		c.Log.Warnf("Failed find product for delete : %+v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fiber.NewError(fiber.StatusNotFound, "product not found")
		}
		return fiber.ErrInternalServerError
	}

	if err := c.ProductRepository.Delete(tx, product); err != nil {
		c.Log.Warnf("Failed delete product : %+v", err)
		return fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit delete product tx : %+v", err)
		return fiber.ErrInternalServerError
	}

	c.ImageStorage.DeleteByURL(product.ImageURL)
	c.CacheRepository.Delete(ctx, product.ID.String())
	if c.ProductProducer != nil {
		c.ProductProducer.SendProductEvent(ctx, model.EventTypeProductDeleted, product)
	}

	return nil
}
