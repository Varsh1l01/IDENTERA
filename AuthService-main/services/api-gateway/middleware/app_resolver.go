package middleware

import (
	"context"
	"fmt"
	"time"

	pbDev "github.com/Varsh1l01/IDENTERA/proto/developer"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type AppResolver struct {
	redisClient *redis.Client
	devClient   pbDev.DeveloperServiceClient
	local       *TTLCache[string] // public app_id -> UUID; the mapping never changes
}

func NewAppResolver(redisClient *redis.Client, devClient pbDev.DeveloperServiceClient) *AppResolver {
	return &AppResolver{
		redisClient: redisClient,
		devClient:   devClient,
		local:       NewTTLCache[string](10*time.Minute, 10000),
	}
}

func (r *AppResolver) ResolveAppID(c *gin.Context, publicAppID string) (string, error) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	if id, ok := r.local.Get(publicAppID); ok {
		return id, nil
	}
	cacheKey := fmt.Sprintf("app_uuid:%s", publicAppID)

	cached, err := r.redisClient.Get(ctx, cacheKey).Result()
	if err == nil && cached != "" {
		r.local.Set(publicAppID, cached)
		return cached, nil
	}

	resp, err := r.devClient.GetPublicApp(ctx, &pbDev.GetPublicAppRequest{AppId: publicAppID})
	if err != nil {
		return "", err
	}

	if resp.Found && resp.App != nil && resp.App.Id != "" {
		r.redisClient.Set(ctx, cacheKey, resp.App.Id, 24*time.Hour)
		r.local.Set(publicAppID, resp.App.Id)
		return resp.App.Id, nil
	}

	return "", fmt.Errorf("app not found: %s", publicAppID)
}
