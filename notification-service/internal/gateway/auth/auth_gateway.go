package auth

import (
	"context"
	"time"

	authv1 "github.com/femas66/mini-ecommerce/pkg/proto/auth/v1"
	"github.com/femas66/notification-service/internal/entity"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// AuthGateway resolves user contact details from auth-service via gRPC when enabled.
type AuthGateway struct {
	Client  authv1.AuthServiceClient
	Timeout time.Duration
	Log     *logrus.Logger
}

// NewAuthGateway initializes a gRPC AuthService client when enabled.
func NewAuthGateway(enabled bool, addr string, timeout time.Duration, log *logrus.Logger) (*AuthGateway, func() error, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	if !enabled || addr == "" {
		return &AuthGateway{Timeout: timeout, Log: log}, func() error { return nil }, nil
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}

	return &AuthGateway{
		Client:  authv1.NewAuthServiceClient(conn),
		Timeout: timeout,
		Log:     log,
	}, conn.Close, nil
}

// GetUserContact fetches user contact info from auth-service via gRPC.
func (g *AuthGateway) GetUserContact(ctx context.Context, userID string) (*entity.UserContact, error) {
	if g == nil || g.Client == nil || userID == "" {
		return nil, nil
	}

	callCtx, cancel := context.WithTimeout(ctx, g.Timeout)
	defer cancel()

	resp, err := g.Client.GetUserByID(callCtx, &authv1.GetUserByIDRequest{UserId: userID})
	if err != nil {
		g.Log.WithError(err).WithField("user_id", userID).Warn("grpc auth-service GetUserByID failed")
		return nil, err
	}

	return &entity.UserContact{
		UserID:    resp.GetId(),
		Email:     resp.GetEmail(),
		Name:      resp.GetName(),
		Role:      resp.GetRole(),
		IsActive:  resp.GetIsActive(),
		UpdatedAt: time.Now().UTC(),
	}, nil
}
