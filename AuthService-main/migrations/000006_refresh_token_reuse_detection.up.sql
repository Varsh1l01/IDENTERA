-- Remember the refresh-token hash that was rotated out of each session, so a
-- replay of an already-used refresh token can be detected and the session revoked.
ALTER TABLE sessions
ADD COLUMN previous_refresh_token_hash VARCHAR(255);

CREATE INDEX idx_sessions_previous_refresh_token_hash
ON sessions(previous_refresh_token_hash)
WHERE previous_refresh_token_hash IS NOT NULL;
