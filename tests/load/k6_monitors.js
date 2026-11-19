import http from "k6/http";
import { check, sleep } from "k6";
import { Counter, Rate, Trend } from "k6/metrics";

const baseURL = __ENV.STATMAN_BASE_URL ?? "http://127.0.0.1:8080";
const token = __ENV.STATMAN_API_TOKEN ?? "";
const monitorCount = Number(__ENV.MONITOR_COUNT ?? 50);
const targetURL = __ENV.TARGET_URL ?? "http://127.0.0.1:8099/health";
const cleanup = (__ENV.CLEANUP ?? "true") !== "false";

const apiLatency = new Trend("statman_api_latency", true);
const monitorCreateFailures = new Counter("statman_monitor_create_failures");
const resultSuccess = new Rate("statman_result_success");

export const options = {
  scenarios: {
    monitor_lifecycle: {
      executor: "ramping-vus",
      startVUs: 1,
      stages: [
        { duration: "15s", target: 5 },
        { duration: "60s", target: 5 },
        { duration: "15s", target: 0 },
      ],
    },
  },
  thresholds: {
    http_req_failed: ["rate<0.01"],
    "http_req_duration{endpoint:monitors}": ["p(95)<500"],
    statman_result_success: ["rate>0.99"],
  },
};

function headers() {
  return {
    Authorization: `Bearer ${token}`,
    "Content-Type": "application/json",
  };
}

export function setup() {
  if (!token) {
    throw new Error("STATMAN_API_TOKEN is required");
  }
  const ids = [];
  for (let index = 0; index < monitorCount; index += 1) {
    const payload = JSON.stringify({
      name: `k6 monitor ${index + 1}`,
      description: "Created by tests/load/k6_monitors.js",
      type: "http",
      config: { url: targetURL, expected_status: [200] },
      interval_seconds: 60,
      timeout_ms: 5000,
      failure_threshold: 3,
      recovery_threshold: 1,
      tags: ["k6", "load"],
    });
    const response = http.post(`${baseURL}/api/v1/monitors`, payload, {
      headers: headers(),
      tags: { endpoint: "create" },
    });
    apiLatency.add(response.timings.duration);
    const ok = check(response, {
      "monitor created": (res) => res.status === 201,
    });
    if (!ok) {
      monitorCreateFailures.add(1);
      continue;
    }
    ids.push(response.json("id"));
  }
  return { ids };
}

export default function (data) {
  const ids = data.ids ?? [];
  if (ids.length === 0) {
    sleep(1);
    return;
  }
  const id = ids[Math.floor(Math.random() * ids.length)];

  const results = http.get(`${baseURL}/api/v1/monitors/${id}/results?limit=1`, {
    headers: headers(),
    tags: { endpoint: "results" },
  });
  apiLatency.add(results.timings.duration);
  const ok = check(results, {
    "results endpoint responds": (res) => res.status === 200,
  });
  resultSuccess.add(ok);

  const list = http.get(`${baseURL}/api/v1/monitors?limit=50`, {
    headers: headers(),
    tags: { endpoint: "monitors" },
  });
  apiLatency.add(list.timings.duration);
  check(list, {
    "monitors endpoint responds": (res) => res.status === 200,
  });

  sleep(1);
}

export function teardown(data) {
  if (!cleanup) {
    return;
  }
  for (const id of data.ids ?? []) {
    http.del(`${baseURL}/api/v1/monitors/${id}`, null, {
      headers: headers(),
      tags: { endpoint: "delete" },
    });
  }
}
