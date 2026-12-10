package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Identity struct {
	ID             string
	UserID         string
	Provider       string
	ProviderUserID *string
	PasswordHash   *string
	CreatedAt      time.Time
}

type IdentityRepository struct {
	db *pgxpool.Pool
}

func NewIdentityRepository(db *pgxpool.Pool) *IdentityRepository {
	return &IdentityRepository{db: db}
}

func (r *IdentityRepository) Create(ctx context.Context, userID, provider string, providerUserID, passwordHash *string) (*Identity, error) {
	identity := &Identity{}
	err := r.db.QueryRow(ctx, `
		INSERT INTO user_identities (user_id, provider, provider_user_id, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id, user_id, provider, provider_user_id, password_hash, created_at
	`, userID, provider, providerUserID, passwordHash).Scan(
		&identity.ID, &identity.UserID, &identity.Provider,
		&identity.ProviderUserID, &identity.PasswordHash, &identity.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return identity, nil
}

// FindByProviderID looks up a social identity within one app. Users are scoped
// per app, so the same Google/GitHub account may have one identity per app.
func (r *IdentityRepository) FindByProviderID(ctx context.Context, appID, provider, providerUserID string) (*Identity, error) {
	identity := &Identity{}
	err := r.db.QueryRow(ctx, `
		SELECT ui.id, ui.user_id, ui.provider, ui.provider_user_id, ui.created_at
		FROM user_identities ui
		JOIN users u ON u.id = ui.user_id
		WHERE ui.provider = $1 AND ui.provider_user_id = $2 AND u.app_id = $3
	`, provider, providerUserID, appID).Scan(
		&identity.ID, &identity.UserID, &identity.Provider,
		&identity.ProviderUserID, &identity.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return identity, nil
}

func (r *IdentityRepository) FindByUserAndProvider(ctx context.Context, userID, provider string) (*Identity, error) {
	identity := &Identity{}
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, provider, provider_user_id, password_hash, created_at
		FROM user_identities WHERE user_id = $1 AND provider = $2
	`, userID, provider).Scan(
		&identity.ID, &identity.UserID, &identity.Provider,
		&identity.ProviderUserID, &identity.PasswordHash, &identity.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return identity, nil
}

func (r *IdentityRepository) FindLatestByUserID(ctx context.Context, userID string) (*Identity, error) {
	identity := &Identity{}
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, provider, provider_user_id, created_at
		FROM user_identities WHERE user_id = $1 ORDER BY created_at DESC LIMIT 1
	`, userID).Scan(
		&identity.ID, &identity.UserID, &identity.Provider,
		&identity.ProviderUserID, &identity.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return identity, nil
}

func (r *IdentityRepository) UpdatePasswordHash(ctx context.Context, userID, newHash string) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE user_identities SET password_hash = $2
		WHERE user_id = $1 AND provider = 'email'
	`, userID, newHash)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
