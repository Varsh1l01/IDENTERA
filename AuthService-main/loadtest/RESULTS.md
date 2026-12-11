# Load-test results

**Dates:** 10–11 December 2026 · **Script:** `loadtest/k6-auth.js` · **Raw data:** `results/summary-*.json`

## Environment (important for reading the numbers)

Everything ran on **one laptop**, so k6, Docker's VM, PostgreSQL, Redis and all four services competed for the same CPU:

- Intel Core i5-1235U (15 W mobile CPU, 2 performance + 8 efficiency cores, 12 threads), 7.7 GB RAM
- Docker Desktop on Windows (WSL 2), VM with 12 vCPUs / 3.7 GB
- k6 ran as a container on the same Docker network as the gateway
- Other unrelated container stacks were running on the same machine at the same time
- Gateway in `GIN_MODE=release`, login rate limit raised for the test only

These are **not** dedicated-hardware numbers; they show behaviour under heavy CPU contention.

## Best laptop results (in-memory caching, other containers stopped, 11 Dec 2026)

Same script and endpoint mix; only IDENTERA's containers and k6 were running.

| Run | Concurrent users | Requests (60 s) | Throughput | p95 | p99 | Failed |
|---|---|---|---|---|---|---|
| F | 400 | 255,791 | **~4,260 req/s** | 672 ms | 870 ms | **0.000%** |
| G | 100 | 238,121 | **~3,970 req/s** | 102 ms | 189 ms | **0.000%** |

| Endpoint | Run G median | Run G p95 | Run F p95 |
|---|---|---|---|
| `GET /api/v1/apps/:id/jwks` | 7.5 ms | **36 ms** | 71 ms |
| `GET /api/v1/public/apps/:id` | 7.4 ms | **36 ms** | 72 ms |
| `POST /api/v1/verify` | 8.4 ms | **39 ms** | 76 ms |
| `GET /api/v1/userinfo` | 21.4 ms | 66 ms | 112 ms |
| `POST /oauth/refresh` | 96 ms | 221 ms | 956 ms |

The overall p95 is dominated by refresh (RS256 signing, 10% of requests). The 7,300 req/s / p95 < 50 ms
target was **not** reached on this laptop.

## With other workloads running (11 Dec 2026)

The gateway now keeps data that is read on every request but rarely changes in memory with short TTLs:
parsed public keys per app (30 s), JWKS (10 s), public app config (15 s), successful API-key checks (30 s)
and app-ID resolution. Caches are invalidated immediately on key rotation, API-key rotation, app updates and
provider changes made through the gateway. User profiles (userinfo) and sessions (refresh) are still read
from the database on every request.

| Run | Concurrent users | Requests (60 s) | Throughput | p95 | p99 | Failed |
|---|---|---|---|---|---|---|
| D | 400 | 154,967 | **~2,580 req/s** | 996 ms | 1,497 ms | **0.000%** |
| E | 100 | 145,074 | **~2,420 req/s** | 151 ms | 291 ms | **0.000%** |

Per endpoint:

| Endpoint | Run E median | Run E p95 | Run D p95 | Work per request |
|---|---|---|---|---|
| `GET /api/v1/apps/:id/jwks` | 14.2 ms | 64 ms | 137 ms | memory |
| `GET /api/v1/public/apps/:id` | 14.0 ms | 65 ms | 132 ms | memory |
| `POST /api/v1/verify` | 15.5 ms | 69 ms | 142 ms | memory key lookup + RS256 verify |
| `GET /api/v1/userinfo` | 36.8 ms | 118 ms | 223 ms | RS256 verify + gRPC + PostgreSQL |
| `POST /oauth/refresh` | 131 ms | 350 ms | 1,667 ms | 2 PostgreSQL reads + AES decrypt + **RS256 sign** |

**Compared with before caching (run C): 3.7× the throughput at 400 users, with 0 failures.**

**Where the CPU went during run E** (12-thread laptop, `docker stats`): k6 itself ~2.7 cores, gateway ~1.9,
token-service ~2.1 (RSA signing), PostgreSQL ~0.9, user-service ~0.5, plus unrelated containers. Throughput was
the same at 100 and 400 users, so the machine was saturated: the ceiling here is the hardware, not the code.
Refresh is bounded by RSA-2048 signing (~3–4 ms of CPU per signature on this CPU).

## Earlier results (before caching, 10 Dec 2026)

### Token endpoints (JWKS, public config, verify, userinfo, refresh)

| Run | Concurrent users | Requests (60 s) | Throughput | p50 | p95 | p99 | Failed |
|---|---|---|---|---|---|---|---|
| A (first run, debug mode) | 400 | 65,554 | ~1,090 req/s | – | 894 ms | 1,386 ms | **0.000%** |
| B | 50 | 49,739 | ~830 req/s | – | 152 ms | 263 ms | **0.000%** |
| C | 400 | 42,123 | ~700 req/s | – | 1,533 ms | 2,283 ms | **0.000%** |

Per-endpoint latency, run B (50 users):

| Endpoint | Median | p95 | Work per request |
|---|---|---|---|
| `GET /api/v1/apps/:id/jwks` | 14.6 ms | 56 ms | 2 Redis reads (served from the JWKS cache) |
| `GET /api/v1/public/apps/:id` | 51.7 ms | 144 ms | gRPC + PostgreSQL |
| `POST /api/v1/verify` | 62.7 ms | 165 ms | API-key check + key lookup + RS256 verify |
| `GET /api/v1/userinfo` | 71.0 ms | 186 ms | key lookup + RS256 verify + user lookup |
| `POST /oauth/refresh` | 86.7 ms | 219 ms | session lookup + AES decrypt + RS256 sign |

### Email/password login (bcrypt cost 12)

| Run | Offered rate | Completed | Avg latency | p95 | Failed |
|---|---|---|---|---|---|
| A | 30/s | 367 | 16.4 s | 23.3 s | 0.000% |
| C | 10/s | 284 | 7.6 s | 11.8 s | 0.000% |

Login saturates at **about 9 logins/s** on this laptop. That is expected: one bcrypt-12 check costs
~0.29 s of CPU on one core, and the laptop throttles under sustained load.

## Reading the results

- **Zero failed requests in every run** (over 950,000 requests in total, 100% of checks passed): under overload
  the system slows down but does not drop or corrupt requests.
- In-memory caching raised the laptop ceiling from **~700 to ~2,500 req/s** with other workloads running, and
  to **~4,260 req/s** with only IDENTERA running; beyond that the CPU is saturated (k6 alone uses ~2.7 cores).
- At 400 users the closed-loop test simply queues requests (throughput ≈ users / latency), so p95 rises.
- The targets in the script (p95 < 50 ms at 400 users, i.e. well over 7,000 req/s by Little's law) need
  dedicated hardware: services, database and load generator on separate machines. They were **not** reached here.

## How to get production-grade numbers

1. Run the services on a dedicated host (or several replicas behind a load balancer) and k6 on a separate machine.
2. Size the PostgreSQL pool (`pool_max_conns` in `DATABASE_URL`) for the replica count.
3. Run `token_endpoints` and `email_login` separately, and report them separately.
