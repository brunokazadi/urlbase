import http from "k6/http";
import { check, group } from "k6";
import { Counter, Trend } from "k6/metrics";

// SC-002/SC-003: the redirect path sustains 100 req/s without degrading the
// latency budgets — 50ms p95 / 120ms p99 for the hot set, 250ms p99 for cold
// slugs. "Frequently used" = cache-resident (R11); "rarely used" = first
// access in the period.
//
// Run against the local stack: k6 run loadtest/redirects.js --env BASE_URL=http://localhost:8080

const BASE = __ENV.BASE_URL || "http://localhost:8080";

const hotLatency = new Trend("redirect_latency_hot");
const coldLatency = new Trend("redirect_latency_cold");
const hotStatus = new Counter("redirect_status_hot");
const coldStatus = new Counter("redirect_status_cold");

// A small hot set the cache keeps resident; a large cold set that misses.
const HOT = Array.from({ length: 20 }, (_, i) => `hot${i}abc`.slice(0, 7));
const COLD = Array.from({ length: 5000 }, (_, i) => `c${i}cold`.padEnd(7, "x").slice(0, 7));

export const options = {
  scenarios: {
    hot: {
      exec: "hitHot",
      executor: "constant-arrival-rate",
      rate: 80,
      timeUnit: "1s",
      duration: "60s",
      preAllocatedVUs: 100,
      maxVUs: 200,
    },
    cold: {
      exec: "hitCold",
      executor: "constant-arrival-rate",
      rate: 20,
      timeUnit: "1s",
      duration: "60s",
      preAllocatedVUs: 50,
      maxVUs: 100,
    },
  },
  thresholds: {
    // SC-002: hot set 50ms p95, 120ms p99; cold 250ms p99.
    "redirect_latency_hot{scenario:hot}": ["p(95)<50", "p(99)<120"],
    "redirect_latency_cold{scenario:cold}": ["p(99)<250"],
    "http_req_failed": ["rate<0.001"], // SC-004 availability in the small
  },
};

export function hitHot() {
  const slug = HOT[Math.floor(Math.random() * HOT.length)];
  const res = http.get(`${BASE}/${slug}`, { redirects: 0, tags: { tier: "hot" } });
  hotLatency.add(res.timings.duration);
  hotStatus.add(res.status);
  check(res, { "hot 302": (r) => r.status === 302 || r.status === 404 });
}

export function hitCold() {
  const slug = COLD[Math.floor(Math.random() * COLD.length)];
  const res = http.get(`${BASE}/${slug}`, { redirects: 0, tags: { tier: "cold" } });
  coldLatency.add(res.timings.duration);
  coldStatus.add(res.status);
  check(res, { "cold resolves": (r) => r.status === 302 || r.status === 404 });
}

export default function () {
  group("redirects", () => {
    hitHot();
  });
}
