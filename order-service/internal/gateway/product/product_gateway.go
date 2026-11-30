package product

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	productv1 "github.com/femas66/mini-ecommerce/pkg/proto/product/v1"
	"github.com/femas66/order-service/internal/entity"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// ProductGateway fetches authoritative product details from product-service
// via gRPC (when enabled) or HTTP REST API as fallback.
type ProductGateway struct {
	GRPCClient productv1.ProductServiceClient
	HTTPURL    string
	HTTPClient *http.Client
	Timeout    time.Duration
	Log        *logrus.Logger
}

// NewProductGateway constructs a ProductGateway and returns a cleanup function for any gRPC connection.
func NewProductGateway(
	httpURL string,
	grpcEnabled bool,
	grpcAddr string,
	timeout time.Duration,
	log *logrus.Logger,
) (*ProductGateway, func() error, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	gw := &ProductGateway{
		HTTPURL:    strings.TrimRight(strings.TrimSpace(httpURL), "/"),
		HTTPClient: &http.Client{Timeout: timeout},
		Timeout:    timeout,
		Log:        log,
	}

	if !grpcEnabled || strings.TrimSpace(grpcAddr) == "" {
		return gw, func() error { return nil }, nil
	}

	conn, err := grpc.NewClient(grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}
	gw.GRPCClient = productv1.NewProductServiceClient(conn)

	return gw, conn.Close, nil
}

// FetchProductsByIDs fetches product snapshots from product-service via gRPC or HTTP.
func (g *ProductGateway) FetchProductsByIDs(ctx context.Context, productIDs []string) (map[string]entity.ProductSnapshot, error) {
	res := make(map[string]entity.ProductSnapshot)
	if g == nil || len(productIDs) == 0 {
		return res, nil
	}

	if g.GRPCClient != nil {
		callCtx, cancel := context.WithTimeout(ctx, g.Timeout)
		defer cancel()

		resp, err := g.GRPCClient.GetProductsByIDs(callCtx, &productv1.GetProductsByIDsRequest{
			ProductIds: productIDs,
		})
		if err == nil {
			now := time.Now().UTC()
			for _, p := range resp.GetProducts() {
				res[p.GetId()] = entity.ProductSnapshot{
					ID:        p.GetId(),
					SellerID:  p.GetSellerId(),
					Name:      p.GetName(),
					Price:     p.GetPrice(),
					ImageURL:  p.GetImageUrl(),
					IsActive:  true,
					UpdatedAt: now,
				}
			}
			return res, nil
		}
		g.Log.WithError(err).Warn("grpc product-service lookup failed; falling back to HTTP")
	}

	if g.HTTPURL == "" {
		return res, nil
	}

	for _, id := range productIDs {
		snap, err := g.fetchSingleViaHTTP(ctx, id)
		if err != nil {
			g.Log.WithError(err).WithField("product_id", id).Warn("http product-service lookup failed")
			continue
		}
		if snap != nil {
			res[id] = *snap
		}
	}

	return res, nil
}

func (g *ProductGateway) fetchSingleViaHTTP(ctx context.Context, productID string) (*entity.ProductSnapshot, error) {
	reqCtx, cancel := context.WithTimeout(ctx, g.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fmt.Sprintf("%s/api/v1/products/%s", g.HTTPURL, productID), nil)
	if err != nil {
		return nil, err
	}

	resp, err := g.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("product-service returned status %d", resp.StatusCode)
	}

	var envelope struct {
		Data struct {
			ID       string `json:"id"`
			SellerID string `json:"seller_id"`
			Name     string `json:"name"`
			Price    int64  `json:"price"`
			ImageURL string `json:"image_url"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, err
	}
	if envelope.Data.ID == "" {
		return nil, nil
	}

	return &entity.ProductSnapshot{
		ID:        envelope.Data.ID,
		SellerID:  envelope.Data.SellerID,
		Name:      envelope.Data.Name,
		Price:     envelope.Data.Price,
		ImageURL:  envelope.Data.ImageURL,
		IsActive:  true,
		UpdatedAt: time.Now().UTC(),
	}, nil
}
