package http

import (
	"net/http"

	"github.com/femas66/mini-ecommerce/pkg/middleware"
	"github.com/femas66/product-service/internal/model"
	"github.com/femas66/product-service/internal/usecase"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
)

// ReviewController handles product rating and review HTTP endpoints.
type ReviewController struct {
	Log     *logrus.Logger
	UseCase *usecase.ReviewUseCase
}

// NewReviewController constructs a ReviewController.
func NewReviewController(useCase *usecase.ReviewUseCase, logger *logrus.Logger) *ReviewController {
	return &ReviewController{
		Log:     logger,
		UseCase: useCase,
	}
}

// Create handles POST /api/v1/products/:id/reviews.
func (c *ReviewController) Create(ctx *fiber.Ctx) error {
	request := new(model.CreateReviewRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse create review request : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.Create(ctx.UserContext(), ctx.Params("id"), middleware.GetUserID(ctx), request)
	if err != nil {
		c.Log.Warnf("Failed to create review : %+v", err)
		return err
	}

	return ctx.Status(http.StatusCreated).JSON(model.WebResponse[*model.ReviewResponse]{Data: res})
}

// List handles GET /api/v1/products/:id/reviews.
func (c *ReviewController) List(ctx *fiber.Ctx) error {
	query := new(model.ListReviewsQuery)
	if err := ctx.QueryParser(query); err != nil {
		c.Log.Warnf("Failed to parse list reviews query : %+v", err)
		return fiber.ErrBadRequest
	}

	res, paging, err := c.UseCase.ListByProduct(ctx.UserContext(), ctx.Params("id"), query)
	if err != nil {
		c.Log.Warnf("Failed to list reviews : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.ReviewResponse]{
		Data:   res,
		Paging: paging,
	})
}

// Update handles PUT/PATCH /api/v1/products/:id/reviews/:reviewId.
func (c *ReviewController) Update(ctx *fiber.Ctx) error {
	request := new(model.UpdateReviewRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse update review request : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.Update(
		ctx.UserContext(),
		ctx.Params("id"),
		ctx.Params("reviewId"),
		middleware.GetUserID(ctx),
		request,
	)
	if err != nil {
		c.Log.Warnf("Failed to update review : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.ReviewResponse]{Data: res})
}

// Delete handles DELETE /api/v1/products/:id/reviews/:reviewId.
func (c *ReviewController) Delete(ctx *fiber.Ctx) error {
	if err := c.UseCase.Delete(
		ctx.UserContext(),
		ctx.Params("id"),
		ctx.Params("reviewId"),
		middleware.GetUserID(ctx),
		middleware.GetUserRole(ctx),
	); err != nil {
		c.Log.Warnf("Failed to delete review : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[bool]{Data: true})
}
