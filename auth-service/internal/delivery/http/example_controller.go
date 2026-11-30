package http

import (
	"github.com/femas66/auth-service/internal/model"
	"github.com/femas66/auth-service/internal/usecase"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
)

type ExampleController struct {
	Log     *logrus.Logger
	UseCase *usecase.ExampleUseCase
}

func NewExampleController(useCase *usecase.ExampleUseCase, logger *logrus.Logger) *ExampleController {
	return &ExampleController{
		Log:     logger,
		UseCase: useCase,
	}
}

func (c *ExampleController) FindByToken(ctx *fiber.Ctx) error {
	response, err := c.UseCase.FindByToken(ctx.UserContext(), &model.FindByTokenExampleRequest{
		Token: ctx.Query("token"),
	})
	if err != nil {
		c.Log.Warnf("Failed to find by token : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.UserResponse]{Data: response})
}
