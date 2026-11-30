package response

import (
	"errors"
	"net/http"

	"github.com/femas66/mini-ecommerce/pkg/apperror"
	"github.com/gofiber/fiber/v2"
)

// PageMetadata carries pagination details for list endpoints.
type PageMetadata struct {
	Page      int   `json:"page"`
	Size      int   `json:"size"`
	TotalItem int64 `json:"total_item"`
	TotalPage int64 `json:"total_page"`
}

// WebResponse is the standard JSON response envelope across all services.
type WebResponse[T any] struct {
	Data   T             `json:"data"`
	Paging *PageMetadata `json:"paging,omitempty"`
	Errors string        `json:"errors,omitempty"`
}

// PageResponse is the standard paginated JSON response envelope.
type PageResponse[T any] struct {
	Data         []T          `json:"data,omitempty"`
	PageMetadata PageMetadata `json:"paging,omitempty"`
}

// OK sends a 200 OK JSON response with data.
func OK[T any](c *fiber.Ctx, data T) error {
	return c.Status(http.StatusOK).JSON(WebResponse[T]{
		Data: data,
	})
}

// Created sends a 201 Created JSON response with data.
func Created[T any](c *fiber.Ctx, data T) error {
	return c.Status(http.StatusCreated).JSON(WebResponse[T]{
		Data: data,
	})
}

// Paginated sends a 200 OK JSON response with paginated data and metadata.
func Paginated[T any](c *fiber.Ctx, data T, paging *PageMetadata) error {
	return c.Status(http.StatusOK).JSON(WebResponse[T]{
		Data:   data,
		Paging: paging,
	})
}

// Fail sends a JSON error response with the given status code and error message.
func Fail(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(WebResponse[any]{
		Errors: message,
	})
}

// HandleError maps *fiber.Error, *apperror.AppError, or generic error into WebResponse.
func HandleError(c *fiber.Ctx, err error) error {
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return Fail(c, fiberErr.Code, fiberErr.Message)
	}

	if appErr, ok := apperror.AsAppError(err); ok {
		return Fail(c, appErr.Status, appErr.Message)
	}

	return Fail(c, http.StatusInternalServerError, "internal server error")
}
