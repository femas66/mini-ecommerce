package repository

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

// UnreadCacheRepository caches unread in-app notification counts in Redis.
type UnreadCacheRepository struct {
	Client *redis.Client
	Log    *logrus.Logger
	TTL    time.Duration
}

// NewUnreadCacheRepository constructs an UnreadCacheRepository.
func NewUnreadCacheRepository(client *redis.Client, ttl time.Duration, log *logrus.Logger) *UnreadCacheRepository {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &UnreadCacheRepository{
		Client: client,
		Log:    log,
		TTL:    ttl,
	}
}

func (r *UnreadCacheRepository) Get(ctx context.Context, userID string) (int64, bool) {
	if r == nil || r.Client == nil {
		return 0, false
	}
	val, err := r.Client.Get(ctx, unreadKey(userID)).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			r.Log.WithError(err).WithField("user_id", userID).Warn("redis unread cache get failed")
		}
		return 0, false
	}
	count, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 0, false
	}
	return count, true
}

func (r *UnreadCacheRepository) Set(ctx context.Context, userID string, count int64) {
	if r == nil || r.Client == nil {
		return
	}
	if err := r.Client.Set(ctx, unreadKey(userID), strconv.FormatInt(count, 10), r.TTL).Err(); err != nil {
		r.Log.WithError(err).WithField("user_id", userID).Warn("redis unread cache set failed")
	}
}

func (r *UnreadCacheRepository) Delete(ctx context.Context, userID string) {
	if r == nil || r.Client == nil {
		return
	}
	if err := r.Client.Del(ctx, unreadKey(userID)).Err(); err != nil {
		r.Log.WithError(err).WithField("user_id", userID).Warn("redis unread cache delete failed")
	}
}

func unreadKey(userID string) string {
	return "notification:unread:" + userID
}
