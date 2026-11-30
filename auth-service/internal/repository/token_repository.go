package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

// ErrRefreshTokenNotFound indicates a refresh token is missing, expired, or already rotated/revoked.
var ErrRefreshTokenNotFound = errors.New("refresh token not found or revoked")

// TokenRepository manages refresh token state and revocation in Redis.
type TokenRepository struct {
	Client *redis.Client
	Log    *logrus.Logger
}

// NewTokenRepository constructs a Redis-backed TokenRepository.
func NewTokenRepository(client *redis.Client, log *logrus.Logger) *TokenRepository {
	return &TokenRepository{
		Client: client,
		Log:    log,
	}
}

// StoreRefreshToken persists a refresh token JTI and indexes it under the user's token set.
func (r *TokenRepository) StoreRefreshToken(ctx context.Context, userID, jti string, ttl time.Duration) error {
	pipe := r.Client.TxPipeline()
	pipe.Set(ctx, refreshTokenKey(jti), userID, ttl)
	pipe.SAdd(ctx, userTokensKey(userID), jti)
	pipe.Expire(ctx, userTokensKey(userID), ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("store refresh token: %w", err)
	}
	return nil
}

// ConsumeRefreshToken atomically reads and deletes a refresh token JTI to enforce single-use rotation.
func (r *TokenRepository) ConsumeRefreshToken(ctx context.Context, jti string) (string, error) {
	userID, err := r.Client.GetDel(ctx, refreshTokenKey(jti)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", ErrRefreshTokenNotFound
		}
		return "", fmt.Errorf("getdel refresh token: %w", err)
	}
	_ = r.Client.SRem(ctx, userTokensKey(userID), jti).Err()
	return userID, nil
}

// RevokeRefreshToken removes a single refresh token JTI.
func (r *TokenRepository) RevokeRefreshToken(ctx context.Context, userID, jti string) error {
	pipe := r.Client.TxPipeline()
	pipe.Del(ctx, refreshTokenKey(jti))
	if userID != "" {
		pipe.SRem(ctx, userTokensKey(userID), jti)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

// RevokeAllUserTokens revokes all active refresh tokens associated with a user.
func (r *TokenRepository) RevokeAllUserTokens(ctx context.Context, userID string) error {
	setKey := userTokensKey(userID)
	jtis, err := r.Client.SMembers(ctx, setKey).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("list user tokens: %w", err)
	}

	keys := make([]string, 0, len(jtis)+1)
	for _, jti := range jtis {
		keys = append(keys, refreshTokenKey(jti))
	}
	keys = append(keys, setKey)

	if err := r.Client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("delete user tokens: %w", err)
	}
	return nil
}

func refreshTokenKey(jti string) string {
	return "auth:refresh_token:" + jti
}

func userTokensKey(userID string) string {
	return "auth:user_tokens:" + userID
}
