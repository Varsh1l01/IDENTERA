package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	pbDev "github.com/Varsh1l01/IDENTERA/proto/developer"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func AuthMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authorization header required"})
			c.Abort()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization format, use: Bearer <token>"})
			c.Abort()
			return
		}

		tokenString := parts[1]
		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(jwtSecret), nil
		})

		if err != nil || !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			c.Abort()
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token claims"})
			c.Abort()
			return
		}

		developerID, ok := claims["developer_id"].(string)
		if !ok || developerID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing or invalid developer_id claim"})
			c.Abort()
			return
		}
		email, _ := claims["email"].(string)

		c.Set("developer_id", developerID)
		c.Set("email", email)
		c.Next()
	}
}

func ApiKeyMiddleware(devClient pbDev.DeveloperServiceClient, appResolver *AppResolver, hot *HotCache) gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := c.GetHeader("x-api-key")
		if apiKey == "" {
			authHeader := c.GetHeader("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				apiKey = strings.TrimPrefix(authHeader, "Bearer ")
			}
		}

		if apiKey == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "api key required"})
			c.Abort()
			return
		}

		appID := c.GetHeader("x-app-id")
		if appID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "x-app-id header required with api key"})
			c.Abort()
			return
		}

		// Successful checks are cached briefly, keyed by a hash of the key (never the key itself).
		sum := sha256.Sum256([]byte(apiKey))
		cacheKey := appID + "|" + hex.EncodeToString(sum[:])
		if hot != nil {
			if resolved, ok := hot.APIKeys.Get(cacheKey); ok {
				c.Set("api_key_app_id", resolved)
				c.Next()
				return
			}
		}

		resp, err := devClient.VerifyApiKey(c.Request.Context(), &pbDev.VerifyApiKeyRequest{
			AppId:  appID,
			ApiKey: apiKey,
		})
		if err != nil || !resp.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid api key"})
			c.Abort()
			return
		}

		resolvedAppID, err := appResolver.ResolveAppID(c, appID)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid api key"})
			c.Abort()
			return
		}

		if hot != nil {
			hot.APIKeys.Set(cacheKey, resolvedAppID)
		}
		c.Set("api_key_app_id", resolvedAppID)
		c.Next()
	}
}

// CORSMiddleware sets CORS headers. With allowedOrigins = ["*"] any origin is
// allowed (bearer tokens, no cookies). Otherwise only listed origins are echoed.
func CORSMiddleware(allowedOrigins []string) gin.HandlerFunc {
	allowAll := len(allowedOrigins) == 0
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if o == "*" {
			allowAll = true
		}
		allowed[o] = true
	}
	return func(c *gin.Context) {
		if allowAll {
			c.Header("Access-Control-Allow-Origin", "*")
		} else {
			c.Header("Vary", "Origin")
			if origin := c.GetHeader("Origin"); allowed[origin] {
				c.Header("Access-Control-Allow-Origin", origin)
			}
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, x-api-key, x-app-id")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
