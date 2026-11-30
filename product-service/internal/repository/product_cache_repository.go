package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/femas66/product-service/internal/model"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

// ProductCacheRepository caches product detail responses in Redis.
type ProductCacheRepository struct {
	Client *redis.Client
	Log    *logrus.Logger
	TTL    time.Duration
}

// NewProductCacheRepository constructs a ProductCacheRepository.
func NewProductCacheRepository(client *redis.Client, ttl time.Duration, log *logrus.Logger) *ProductCacheRepository {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &ProductCacheRepository{
		Client: client,
		Log:    log,
		TTL:    ttl,
	}
}

func (r *ProductCacheRepository) Get(ctx context.Context, productID string) (*model.ProductResponse, bool) {
	if r == nil || r.Client == nil {
		return nil, false
	}

	raw, err := r.Client.Get(ctx, productCacheKey(productID)).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			r.Log.WithError(err).WithField("product_id", productID).Warn("redis product cache get failed")
		}
		return nil, false
	}

	var res model.ProductResponse
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		return nil, false
	}
	return &res, true
}

func (r *ProductCacheRepository) Set(ctx context.Context, product *model.ProductResponse) {
	if r == nil || r.Client == nil || product == nil {
		return
	}

	payload, err := json.Marshal(product)
	if err != nil {
		return
	}
	if err := r.Client.Set(ctx, productCacheKey(product.ID), payload, r.TTL).Err(); err != nil {
		r.Log.WithError(err).WithField("product_id", product.ID).Warn("redis product cache set failed")
	}
}

func (r *ProductCacheRepository) Delete(ctx context.Context, productID string) {
	if r == nil || r.Client == nil {
		return
	}
	if err := r.Client.Del(ctx, productCacheKey(productID)).Err(); err != nil {
		r.Log.WithError(err).WithField("product_id", productID).Warn("redis product cache delete failed")
	}
}

func productCacheKey(productID string) string {
	return "product:detail:" + productID
}
