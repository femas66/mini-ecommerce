package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/femas66/mini-ecommerce/pkg/middleware"
	"github.com/femas66/mini-ecommerce/pkg/upload"
	"github.com/femas66/product-service/internal/model"
	"github.com/femas66/product-service/internal/usecase"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
)

// ProductController handles product management HTTP endpoints.
type ProductController struct {
	Log          *logrus.Logger
	UseCase      *usecase.ProductUseCase
	MaxImageSize int64
}

// NewProductController constructs a ProductController.
func NewProductController(useCase *usecase.ProductUseCase, maxImageSize int64, logger *logrus.Logger) *ProductController {
	if maxImageSize <= 0 {
		maxImageSize = upload.DefaultMaxImageSize
	}
	return &ProductController{
		Log:          logger,
		UseCase:      useCase,
		MaxImageSize: maxImageSize,
	}
}

// Create handles POST /api/v1/products (multipart/form-data).
func (c *ProductController) Create(ctx *fiber.Ctx) error {
	priceStr := strings.TrimSpace(ctx.FormValue("price"))
	if priceStr == "" {
		return fiber.NewError(fiber.StatusBadRequest, "price is required")
	}
	price, err := strconv.ParseInt(priceStr, 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "price must be a valid integer")
	}

	fileHeader, err := ctx.FormFile("image")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "product image is required")
	}

	validatedImg, err := upload.ValidateMultipartImage(fileHeader, &upload.ImageOptions{
		MaxSizeBytes: c.MaxImageSize,
	})
	if err != nil {
		c.Log.Warnf("Rejected product image upload : %+v", err)
		return mapUploadError(err)
	}

	request := &model.CreateProductRequest{
		SellerID:    middleware.GetUserID(ctx),
		Name:        ctx.FormValue("name"),
		Description: ctx.FormValue("description"),
		Price:       price,
		Image:       validatedImg,
	}

	res, err := c.UseCase.Create(ctx.UserContext(), request)
	if err != nil {
		c.Log.Warnf("Failed to create product : %+v", err)
		return err
	}

	return ctx.Status(http.StatusCreated).JSON(model.WebResponse[*model.ProductResponse]{Data: res})
}

// List handles GET /api/v1/products.
func (c *ProductController) List(ctx *fiber.Ctx) error {
	query := new(model.ListProductsQuery)
	if err := ctx.QueryParser(query); err != nil {
		c.Log.Warnf("Failed to parse list products query : %+v", err)
		return fiber.ErrBadRequest
	}

	res, paging, err := c.UseCase.List(ctx.UserContext(), query)
	if err != nil {
		c.Log.Warnf("Failed to list products : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.ProductResponse]{
		Data:   res,
		Paging: paging,
	})
}

// GetByID handles GET /api/v1/products/:id.
func (c *ProductController) GetByID(ctx *fiber.Ctx) error {
	res, err := c.UseCase.GetByID(ctx.UserContext(), ctx.Params("id"))
	if err != nil {
		c.Log.Warnf("Failed to get product by id : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.ProductResponse]{Data: res})
}

// Update handles PUT/PATCH /api/v1/products/:id (supports multipart/form-data or application/json).
func (c *ProductController) Update(ctx *fiber.Ctx) error {
	request := new(model.UpdateProductRequest)
	contentType := strings.ToLower(ctx.Get("Content-Type"))

	if strings.HasPrefix(contentType, "multipart/form-data") {
		form, err := ctx.MultipartForm()
		if err != nil {
			c.Log.Warnf("Failed to parse multipart form : %+v", err)
			return fiber.ErrBadRequest
		}

		if vals, ok := form.Value["name"]; ok && len(vals) > 0 {
			name := vals[0]
			request.Name = &name
		}
		if vals, ok := form.Value["description"]; ok && len(vals) > 0 {
			desc := vals[0]
			request.Description = &desc
		}
		if vals, ok := form.Value["price"]; ok && len(vals) > 0 && strings.TrimSpace(vals[0]) != "" {
			price, parseErr := strconv.ParseInt(strings.TrimSpace(vals[0]), 10, 64)
			if parseErr != nil {
				return fiber.NewError(fiber.StatusBadRequest, "price must be a valid integer")
			}
			request.Price = &price
		}

		if files, ok := form.File["image"]; ok && len(files) > 0 {
			validatedImg, imgErr := upload.ValidateMultipartImage(files[0], &upload.ImageOptions{
				MaxSizeBytes: c.MaxImageSize,
			})
			if imgErr != nil {
				c.Log.Warnf("Rejected product image update : %+v", imgErr)
				return mapUploadError(imgErr)
			}
			request.Image = validatedImg
		}
	} else {
		var jsonReq struct {
			Name        *string `json:"name"`
			Description *string `json:"description"`
			Price       *int64  `json:"price"`
		}
		if err := ctx.BodyParser(&jsonReq); err != nil {
			c.Log.Warnf("Failed to parse update product json : %+v", err)
			return fiber.ErrBadRequest
		}
		request.Name = jsonReq.Name
		request.Description = jsonReq.Description
		request.Price = jsonReq.Price
	}

	res, err := c.UseCase.Update(ctx.UserContext(), ctx.Params("id"), request)
	if err != nil {
		c.Log.Warnf("Failed to update product : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.ProductResponse]{Data: res})
}

// Delete handles DELETE /api/v1/products/:id.
func (c *ProductController) Delete(ctx *fiber.Ctx) error {
	if err := c.UseCase.Delete(ctx.UserContext(), ctx.Params("id")); err != nil {
		c.Log.Warnf("Failed to delete product : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[bool]{Data: true})
}

func mapUploadError(err error) error {
	switch {
	case errors.Is(err, upload.ErrFileTooLarge):
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, err.Error())
	default:
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
}
