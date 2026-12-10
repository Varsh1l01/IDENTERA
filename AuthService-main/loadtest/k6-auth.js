// IDENTERA k6 load test.
//
// Scenario "token_endpoints": 400 concurrent virtual users for 60 s against the
// stateless / lightweight auth endpoints that every request in a tenant system
// depends on (JWKS, public app config, server-side token verification, userinfo,
// access-token refresh).
//
// Scenario "email_login": starts after the first one and drives email/password
// login at a fixed arrival rate. Login is deliberately CPU-bound (bcrypt cost 12),
// so it is measured separately instead of being mixed into the req/s figure.
//
// Usage (see loadtest/README.md):
//   k6 run -e BASE_URL=http://localhost:8080 loadtest/k6-auth.js
import http from 'k6/http';
import { check } from 'k6';
import { Counter } from 'k6/metrics';

const BASE = __ENV.BASE_URL || 'http://localhost:8080';
const VUS = Number(__ENV.VUS || 400);
const DURATION = __ENV.DURATION || '60s';
const LOGIN_RATE = Number(__ENV.LOGIN_RATE || 30); // logins per second
const LOGIN_DURATION = __ENV.LOGIN_DURATION || '30s';
const REDIRECT = 'http://localhost:3000/auth/callback';
const JSON_HEADERS = { 'Content-Type': 'application/json' };

const unexpected = new Counter('unexpected_responses');

export const options = {
  scenarios: {
    token_endpoints: {
      executor: 'constant-vus',
      exec: 'tokenEndpoints',
      vus: VUS,
      duration: DURATION,
      gracefulStop: '5s',
    },
    email_login: {
      executor: 'constant-arrival-rate',
      exec: 'emailLogin',
      rate: LOGIN_RATE,
      timeUnit: '1s',
      duration: LOGIN_DURATION,
      preAllocatedVUs: 60,
      maxVUs: 200,
      startTime: '70s',
      gracefulStop: '10s',
    },
  },
  thresholds: {
    'http_req_duration{scenario:token_endpoints}': ['p(95)<50'],
    'http_req_failed{scenario:token_endpoints}': ['rate<0.001'],
    'checks{scenario:token_endpoints}': ['rate>0.999'],
    // Login is bcrypt-bound; these thresholds only create per-scenario metrics.
    'http_req_duration{scenario:email_login}': ['p(95)<5000'],
    'http_req_failed{scenario:email_login}': ['rate<0.05'],
    'http_reqs{scenario:token_endpoints}': ['count>0'],
    'http_reqs{scenario:email_login}': ['count>0'],
    // Per-endpoint latency breakdown (reporting only).
    'http_req_duration{endpoint:jwks}': ['p(95)<60000'],
    'http_req_duration{endpoint:public_app}': ['p(95)<60000'],
    'http_req_duration{endpoint:verify}': ['p(95)<60000'],
    'http_req_duration{endpoint:userinfo}': ['p(95)<60000'],
    'http_req_duration{endpoint:refresh}': ['p(95)<60000'],
  },
  summaryTrendStats: ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

// SKIP_LOGIN=1 runs only the token_endpoints scenario.
if (__ENV.SKIP_LOGIN) {
  delete options.scenarios.email_login;
  for (const k of Object.keys(options.thresholds)) if (k.includes('email_login')) delete options.thresholds[k];
}

function post(path, body, headers = JSON_HEADERS, tags = {}) {
  return http.post(`${BASE}${path}`, JSON.stringify(body), { headers, tags });
}

// setup: create a developer, an app and an end user; log in once.
export function setup() {
  const n = `${Date.now()}`;
  const dev = post('/api/v1/developers/register', {
    email: `loadtest-${n}@test.local`, password: 'LoadTest123!', name: 'Load Test',
  });
  if (dev.status !== 201) throw new Error(`developer register failed: ${dev.status} ${dev.body}`);
  const devToken = dev.json('access_token');

  const app = post('/api/v1/developers/apps', { name: 'k6 app', redirect_urls: [REDIRECT] },
    { ...JSON_HEADERS, Authorization: `Bearer ${devToken}` });
  if (app.status !== 201) throw new Error(`create app failed: ${app.status} ${app.body}`);
  const appId = app.json('app.app_id');
  const apiKey = app.json('api_key');

  const email = `user-${n}@test.local`;
  const password = 'UserPass123';
  const reg = post('/auth/register', {
    app_id: appId, email, password, confirm_password: password, name: 'k6 user', redirect_uri: REDIRECT,
  });
  if (reg.status !== 201) throw new Error(`user register failed: ${reg.status} ${reg.body}`);

  return {
    appId, apiKey, email, password,
    accessToken: reg.json('access_token'),
    refreshToken: reg.json('refresh_token'),
  };
}

function expect(res, status, name) {
  const ok = check(res, { [`${name} ${status}`]: (r) => r.status === status });
  if (!ok) unexpected.add(1, { endpoint: name, status: String(res.status) });
}

export function tokenEndpoints(d) {
  // Weighted mix of the read-heavy auth endpoints.
  const r = Math.random();
  if (r < 0.35) {
    expect(http.get(`${BASE}/api/v1/apps/${d.appId}/jwks`, { tags: { endpoint: 'jwks' } }), 200, 'jwks');
  } else if (r < 0.55) {
    expect(http.get(`${BASE}/api/v1/public/apps/${d.appId}`, { tags: { endpoint: 'public_app' } }), 200, 'public_app');
  } else if (r < 0.75) {
    expect(post('/api/v1/verify', { token: d.accessToken, app_id: d.appId },
      { ...JSON_HEADERS, 'x-api-key': d.apiKey, 'x-app-id': d.appId }, { endpoint: 'verify' }), 200, 'verify');
  } else if (r < 0.90) {
    expect(http.get(`${BASE}/api/v1/userinfo`,
      { headers: { Authorization: `Bearer ${d.accessToken}` }, tags: { endpoint: 'userinfo' } }), 200, 'userinfo');
  } else {
    // Refresh without rotation so all VUs can share one session.
    expect(post('/oauth/refresh', { refresh_token: d.refreshToken, app_id: d.appId, rotate_refresh_token: false },
      JSON_HEADERS, { endpoint: 'refresh' }), 200, 'refresh');
  }
}

export function emailLogin(d) {
  expect(post('/auth/login', { app_id: d.appId, email: d.email, password: d.password, redirect_uri: REDIRECT },
    JSON_HEADERS, { endpoint: 'login' }), 200, 'login');
}

export function handleSummary(data) {
  return {
    stdout: textSummary(data),
    [`loadtest/results/summary-${__ENV.RUN_NAME || 'run'}.json`]: JSON.stringify(data, null, 2),
  };
}

// Compact text summary (avoids a remote import of k6-summary).
function textSummary(data) {
  const m = data.metrics;
  const pick = (name) => (m[name] ? m[name].values : null);
  const lines = ['', '=== IDENTERA k6 summary ==='];
  for (const [label, key] of [
    ['token_endpoints', 'http_req_duration{scenario:token_endpoints}'],
    ['email_login', 'http_req_duration{scenario:email_login}'],
  ]) {
    const v = pick(key);
    const r = pick(`http_reqs{scenario:${label}}`);
    const f = pick(`http_req_failed{scenario:${label}}`);
    if (v) lines.push(`${label}: ${r ? r.count : '?'} reqs, ${r ? r.rate.toFixed(1) : '?'} req/s (whole run) | avg ${v.avg.toFixed(2)} ms | p95 ${v['p(95)'].toFixed(2)} ms | p99 ${v['p(99)'].toFixed(2)} ms | max ${v.max.toFixed(2)} ms | failed ${f ? (f.rate * 100).toFixed(3) : '?'}%`);
  }
  for (const ep of ['jwks', 'public_app', 'verify', 'userinfo', 'refresh']) {
    const v = pick(`http_req_duration{endpoint:${ep}}`);
    if (v) lines.push(`  ${ep.padEnd(10)} avg ${v.avg.toFixed(1)} ms | med ${v.med.toFixed(1)} ms | p95 ${v['p(95)'].toFixed(1)} ms`);
  }
  const reqs = pick('http_reqs');
  if (reqs) lines.push(`all requests: ${reqs.count} total, ${reqs.rate.toFixed(1)} req/s overall`);
  const failed = pick('http_req_failed');
  if (failed) lines.push(`http_req_failed rate: ${(failed.rate * 100).toFixed(3)}%`);
  const checks = pick('checks');
  if (checks) lines.push(`checks passed: ${(checks.rate * 100).toFixed(3)}%`);
  lines.push('');
  return lines.join('\n');
}
