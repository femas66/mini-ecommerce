package order

import (
	"context"
	"time"

	orderv1 "github.com/femas66/mini-ecommerce/pkg/proto/order/v1"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// OrderGateway communicates with order-service over gRPC to verify customer purchases.
type OrderGateway struct {
	Client  orderv1.OrderServiceClient
	Timeout time.Duration
	Log     *logrus.Logger
}

// NewOrderGateway initializes a gRPC OrderService client when enabled.
func NewOrderGateway(enabled bool, addr string, timeout time.Duration, log *logrus.Logger) (*OrderGateway, func() error, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	if !enabled || addr == "" {
		return &OrderGateway{Timeout: timeout, Log: log}, func() error { return nil }, nil
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}

	return &OrderGateway{
		Client:  orderv1.NewOrderServiceClient(conn),
		Timeout: timeout,
		Log:     log,
	}, conn.Close, nil
}

// HasUserPurchasedProduct queries order-service via gRPC to check if a user has purchased a product.
func (g *OrderGateway) HasUserPurchasedProduct(ctx context.Context, userID, productID string) (bool, string, time.Time, error) {
	if g == nil || g.Client == nil {
		return false, "", time.Time{}, nil
	}

	callCtx, cancel := context.WithTimeout(ctx, g.Timeout)
	defer cancel()

	resp, err := g.Client.HasUserPurchasedProduct(callCtx, &orderv1.HasUserPurchasedProductRequest{
		UserId:    userID,
		ProductId: productID,
	})
	if err != nil {
		g.Log.WithError(err).WithFields(logrus.Fields{
			"user_id":    userID,
			"product_id": productID,
		}).Warn("grpc order-service HasUserPurchasedProduct failed")
		return false, "", time.Time{}, err
	}

	var purchasedAt time.Time
	if resp.GetPurchasedAt() != nil {
		purchasedAt = resp.GetPurchasedAt().AsTime()
	}

	return resp.GetPurchased(), resp.GetOrderId(), purchasedAt, nil
}
