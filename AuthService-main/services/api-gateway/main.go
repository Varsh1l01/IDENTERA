package main

import (
	"log"
	"time"

	pbDev "github.com/Varsh1l01/IDENTERA/proto/developer"
	pbToken "github.com/Varsh1l01/IDENTERA/proto/token"
	pbUser "github.com/Varsh1l01/IDENTERA/proto/user"
	"github.com/Varsh1l01/IDENTERA/services/api-gateway/config"
	"github.com/Varsh1l01/IDENTERA/services/api-gateway/middleware"
	"github.com/Varsh1l01/IDENTERA/services/api-gateway/routes"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	cfg := config.Load()

	// Redis connection
	redisClient := redis.NewClient(&redis.Options{
		Addr: cfg.RedisURL,
	})
	defer redisClient.Close()

	// Developer Service connection
	devConn, err := grpc.NewClient(cfg.DeveloperServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect to Developer Service: %v", err)
	}
	defer devConn.Close()

	// User Service connection
	userConn, err := grpc.NewClient(cfg.UserServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect to User Service: %v", err)
	}
	defer userConn.Close()

	// Token Service connection
	tokenConn, err := grpc.NewClient(cfg.TokenServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect to Token Service: %v", err)
	}
	defer tokenConn.Close()

	// gRPC clients
	devClient := pbDev.NewDeveloperServiceClient(devConn)
	userClient := pbUser.NewUserServiceClient(userConn)
	tokenClient := pbToken.NewTokenServiceClient(tokenConn)

	// App resolver for app_id to UUID resolution
	appResolver := middleware.NewAppResolver(redisClient, devClient)
	authRateLimiter := middleware.NewAuthRateLimiter(redisClient, middleware.RateLimits{
		Register: cfg.RegisterLimit,
		Forgot:   cfg.ForgotLimit,
		Login:    cfg.LoginLimit,
	})

	// Route handlers
	jwksCache := middleware.NewJWKSCache(redisClient, 60*time.Second)
	hotCache := middleware.NewHotCache()
	devRoutes := routes.NewDeveloperRoutes(devClient, userClient, jwksCache, hotCache)
	authRoutes := routes.NewAuthRoutes(devClient, userClient, tokenClient, appResolver, authRateLimiter, jwksCache, hotCache, cfg.Issuer)

	r := gin.Default()
	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatalf("Failed to configure trusted proxies: %v", err)
	}
	r.Use(middleware.CORSMiddleware(cfg.CORSAllowedOrigins))

	// Developer routes (existing)
	dev := r.Group("/api/v1/developers")
	{
		// Public routes
		dev.POST("/register", devRoutes.Register)
		dev.POST("/login", devRoutes.Login)

		// Protected routes
		auth := dev.Group("", middleware.AuthMiddleware(cfg.JWTSecret))
		{
			auth.POST("/logout", devRoutes.Logout)
			auth.GET("/profile", devRoutes.GetProfile)
			auth.PATCH("/profile", devRoutes.UpdateProfile)

			// App management
			auth.POST("/apps", devRoutes.CreateApp)
			auth.GET("/apps", devRoutes.ListApps)
			auth.GET("/apps/:id", devRoutes.GetApp)
			auth.PATCH("/apps/:id", devRoutes.UpdateApp)
			auth.DELETE("/apps/:id", devRoutes.DeleteApp)

			// App Users
			auth.GET("/apps/:id/users", devRoutes.ListUsers)

			// Key management
			auth.POST("/apps/:id/rotate-secret", devRoutes.RotateApiKey)
			auth.POST("/apps/:id/rotate-keys", devRoutes.RotateSigningKeys)
			auth.GET("/apps/:id/keys", devRoutes.ListSigningKeys)

			// OAuth provider config
			auth.POST("/apps/:id/providers", devRoutes.AddOAuthProvider)
			auth.GET("/apps/:id/providers", devRoutes.ListOAuthProviders)
			auth.PATCH("/apps/:id/providers/:provider", devRoutes.UpdateOAuthProvider)
			auth.DELETE("/apps/:id/providers/:provider", devRoutes.DeleteOAuthProvider)
		}
	}

	// OAuth & Auth routes (new - end-user facing)
	oauth := r.Group("/oauth")
	{
		oauth.GET("/authorize", authRoutes.Authorize)
		oauth.GET("/callback/:provider", authRoutes.Callback)
		oauth.POST("/refresh", authRoutes.RefreshTokens)
		oauth.POST("/revoke", authRoutes.RevokeToken)
	}

	// Email/Password auth routes
	auth := r.Group("/auth")
	{
		auth.POST("/register", authRoutes.Register)
		auth.POST("/login", authRoutes.LoginWithEmail)
		auth.POST("/forgot-password", authRoutes.ForgotPassword)
		auth.POST("/reset-password", authRoutes.ResetPassword)
		auth.POST("/verify-email", authRoutes.VerifyEmail)
	}

	// Public API routes
	api := r.Group("/api/v1")
	{
		api.GET("/public/apps/:app_id", authRoutes.PublicApp)
		api.GET("/apps/:app_id/jwks", authRoutes.JWKS)
		api.POST("/verify", middleware.ApiKeyMiddleware(devClient, appResolver, hotCache), authRoutes.VerifyToken)
		api.GET("/userinfo", authRoutes.UserInfo)
	}

	log.Printf("API Gateway listening on port %s", cfg.HTTPPort)
	if err := r.Run(":" + cfg.HTTPPort); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
