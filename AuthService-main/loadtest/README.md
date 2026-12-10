# IDENTERA load test (k6)

`k6-auth.js` creates its own developer, app and end user in `setup()`, then runs two scenarios:

| Scenario | Executor | What it does |
|---|---|---|
| `token_endpoints` | `constant-vus` (default 400 VUs, 60 s) | Weighted mix: JWKS 35%, public app config 20%, `POST /api/v1/verify` 20%, `GET /api/v1/userinfo` 15%, `POST /oauth/refresh` 10% |
| `email_login` | `constant-arrival-rate` (default 30/s for 30 s, starts at 70 s) | `POST /auth/login`. CPU-bound by design (bcrypt cost 12), so it is measured separately |

## Run it

1. Start the stack: `docker compose up -d` in `AuthService-main/`.
2. The login scenario sends hundreds of logins from one IP, which the per-IP limit (50 / 15 min)
   would block. Raise it **for the test only**:
   ```bash
   AUTH_RL_LOGIN_PER_15M=1000000 docker compose up -d api-gateway
   ```
3. Run k6 (no local install needed; runs on the compose network):
   ```bash
   docker run --rm --network authservice-main_default \
     -v "$PWD/loadtest:/work/loadtest" -w /work \
     -e BASE_URL=http://api-gateway:8080 -e VUS=400 -e LOGIN_RATE=10 -e RUN_NAME=400vus \
     grafana/k6:latest run loadtest/k6-auth.js
   ```
   With k6 installed locally: `k6 run -e BASE_URL=http://localhost:8080 loadtest/k6-auth.js` (or `make loadtest`).
4. Restore the normal limit: `docker compose up -d api-gateway`.

## Options (`-e NAME=value`)

| Variable | Default | Meaning |
|---|---|---|
| `BASE_URL` | `http://localhost:8080` | API gateway URL |
| `VUS` | `400` | Concurrent virtual users for `token_endpoints` |
| `DURATION` | `60s` | Length of `token_endpoints` |
| `LOGIN_RATE` | `30` | Logins per second in `email_login` |
| `LOGIN_DURATION` | `30s` | Length of `email_login` |
| `SKIP_LOGIN` | unset | Set to `1` to run only `token_endpoints` |
| `RUN_NAME` | `run` | Suffix of the JSON summary in `loadtest/results/` |

Thresholds encode the target (p95 < 50 ms, < 0.1% errors for the token endpoints); k6 exits non-zero when a
target is missed. Results from the reference machine are in [RESULTS.md](RESULTS.md).
