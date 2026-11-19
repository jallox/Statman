import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { App } from "@/App";
import { API_BASE_PATH } from "@/lib/api";
import { jsonResponse, renderApp, stubFetch } from "@/test/utils";

const monitorId = "33333333-3333-3333-3333-333333333333";

const session = {
  user: {
    id: "11111111-1111-1111-1111-111111111111",
    email: "owner@example.com",
    name: "Owner",
    role_id: "22222222-2222-2222-2222-222222222222",
    is_active: true,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    last_login_at: null,
  },
  csrf_token: "csrf-token",
  expires_at: "2026-12-31T00:00:00Z",
  role: { id: "22222222-2222-2222-2222-222222222222", name: "owner", permissions: ["*"] },
  permissions: ["*"],
};

const monitor = {
  id: monitorId,
  group_id: null,
  name: "API health",
  description: "Public API heartbeat",
  type: "http",
  config: { url: "https://example.com/health", method: "GET", expected_status: [200] },
  interval_seconds: 60,
  timeout_ms: 10000,
  failure_threshold: 3,
  recovery_threshold: 1,
  degraded_latency_ms: null,
  enabled: true,
  tags: ["api"],
  next_run_at: "2026-11-19T10:04:00Z",
  created_at: "2026-11-01T00:00:00Z",
  updated_at: "2026-11-19T10:00:00Z",
  state: {
    monitor_id: monitorId,
    status: "up",
    consecutive_failures: 0,
    consecutive_successes: 2,
    last_checked_at: "2026-11-19T10:03:00Z",
    last_status_change_at: "2026-11-19T10:02:00Z",
    last_latency_ms: 75,
    updated_at: "2026-11-19T10:03:00Z",
  },
};

const results = {
  items: [
    {
      id: 3,
      monitor_id: monitorId,
      location_id: "local",
      status: "up",
      latency_ms: 75,
      error: "",
      metadata: { status_code: 200 },
      checked_at: "2026-11-19T10:03:00Z",
    },
    {
      id: 2,
      monitor_id: monitorId,
      location_id: "local",
      status: "up",
      latency_ms: 50,
      error: "",
      metadata: { status_code: 200 },
      checked_at: "2026-11-19T10:02:00Z",
    },
    {
      id: 1,
      monitor_id: monitorId,
      location_id: "local",
      status: "down",
      latency_ms: 200,
      error: "timeout",
      metadata: { status_code: 503 },
      checked_at: "2026-11-19T10:01:00Z",
    },
  ],
  next_cursor: null,
};

const uptime = {
  items: [
    { day: "2026-11-18T00:00:00Z", up_checks: 144, total_checks: 144, uptime_pct: 100, avg_latency_ms: 60 },
    { day: "2026-11-19T00:00:00Z", up_checks: 140, total_checks: 144, uptime_pct: 97, avg_latency_ms: 80 },
  ],
};

describe("monitor detail", () => {
  it("renders response history, uptime bars and status transitions from check results", async () => {
    stubFetch((input) => {
      const url = String(input);
      if (url.endsWith(`${API_BASE_PATH}/auth/me`)) return jsonResponse(session);
      if (url.endsWith(`${API_BASE_PATH}/monitors/${monitorId}`)) return jsonResponse(monitor);
      if (url.includes(`${API_BASE_PATH}/monitors/${monitorId}/uptime`)) return jsonResponse(uptime);
      if (url.includes(`${API_BASE_PATH}/monitors/${monitorId}/results`)) return jsonResponse(results);
      return jsonResponse({ items: [] });
    });

    renderApp(<App />, { route: `/monitors/${monitorId}` });

    expect(await screen.findByRole("heading", { name: "API health" })).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Response time history" })).toBeInTheDocument();
    expect(screen.getByText("MIN 50MS / MAX 200MS")).toBeInTheDocument();
    expect(screen.getAllByTitle(/uptime/i)).toHaveLength(2);
    expect(screen.getByRole("heading", { name: "Status transitions" })).toBeInTheDocument();
    expect(screen.getByText(/→ STABLE/)).toBeInTheDocument();
    expect(screen.getAllByText("503")).toHaveLength(1);
  });
});
