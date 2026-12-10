package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Session struct {
	ID               string
	UserID           string
	AppID            string
	RefreshTokenHash string
	UserAgent        string
	IPAddress        string
	CreatedAt        time.Time
	ExpiresAt        time.Time
	RevokedAt        *time.Time
}

type sessionCache struct {
	UserID    string `json:"user_id"`
	AppID     string `json:"app_id"`
	ExpiresAt int64  `json:"expires_at"`
}

type SessionRepository struct {
	db    *pgxpool.Pool
	redis *redis.Client
}

func NewSessionRepository(db *pgxpool.Pool, redis *redis.Client) *SessionRepository {
	return &SessionRepository{db: db, redis: redis}
}

func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// FindByRefreshTokenHash returns the active (not revoked) session for a refresh
// token hash. PostgreSQL is the source of truth: reading Redis first never saved
// the database query, so the lookup goes straight to the indexed column.
func (r *SessionRepository) FindByRefreshTokenHash(ctx context.Context, hash string) (*Session, error) {
	session := &Session{}
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, app_id, refresh_token_hash, user_agent, ip_address, created_at, expires_at, revoked_at
		FROM sessions WHERE refresh_token_hash = $1 AND revoked_at IS NULL
	`, hash).Scan(
		&session.ID, &session.UserID, &session.AppID, &session.RefreshTokenHash,
		&session.UserAgent, &session.IPAddress, &session.CreatedAt, &session.ExpiresAt, &session.RevokedAt,
	)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// RevokeIfReused revokes the active session whose previous (rotated-out) refresh
// token hash matches. Presenting a rotated-out token means it was copied, so the
// whole session is terminated (refresh-token reuse detection). Returns true when
// a session was revoked.
func (r *SessionRepository) RevokeIfReused(ctx context.Context, hash, appID string) (bool, error) {
	var currentHash string
	err := r.db.QueryRow(ctx, `
		UPDATE sessions SET revoked_at = NOW()
		WHERE previous_refresh_token_hash = $1 AND app_id = $2 AND revoked_at IS NULL
		RETURNING refresh_token_hash
	`, hash, appID).Scan(&currentHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	r.redis.Del(ctx, "session:"+currentHash)
	return true, nil
}

func (r *SessionRepository) Revoke(ctx context.Context, sessionID string) error {
	var refreshTokenHash string
	err := r.db.QueryRow(ctx, `
		UPDATE sessions SET revoked_at = NOW()
		WHERE id = $1 AND revoked_at IS NULL
		RETURNING refresh_token_hash
	`, sessionID).Scan(&refreshTokenHash)
	if err != nil {
		return err
	}

	r.redis.Del(ctx, "session:"+refreshTokenHash)
	return nil
}

func (r *SessionRepository) UpdateRefreshToken(ctx context.Context, sessionID, oldHash, newHash string, newExpiresAt time.Time) error {
	var userID, appID string
	err := r.db.QueryRow(ctx, `
		UPDATE sessions
		SET refresh_token_hash = $3, expires_at = $4, previous_refresh_token_hash = $2
		WHERE id = $1 AND refresh_token_hash = $2 AND revoked_at IS NULL
		RETURNING user_id, app_id
	`, sessionID, oldHash, newHash, newExpiresAt).Scan(&userID, &appID)
	if err != nil {
		return err
	}

	r.redis.Del(ctx, fmt.Sprintf("session:%s", oldHash))

	cacheData, _ := json.Marshal(sessionCache{
		UserID:    userID,
		AppID:     appID,
		ExpiresAt: newExpiresAt.Unix(),
	})
	ttl := time.Until(newExpiresAt)
	if ttl > 0 {
		r.redis.Set(ctx, fmt.Sprintf("session:%s", newHash), cacheData, ttl)
	}

	return nil
}

func (r *SessionRepository) GetUserInfo(ctx context.Context, userID, appID string) (string, string, bool, error) {
	var email, provider string
	var emailVerified bool
	err := r.db.QueryRow(ctx, `
		SELECT u.email, COALESCE(ui.provider, 'unknown'), u.email_verified
		FROM users u
		LEFT JOIN user_identities ui ON ui.user_id = u.id
		WHERE u.id = $1 AND u.app_id = $2
		ORDER BY ui.created_at LIMIT 1
	`, userID, appID).Scan(&email, &provider, &emailVerified)
	if err != nil {
		return "", "", false, err
	}
	return email, provider, emailVerified, nil
}
