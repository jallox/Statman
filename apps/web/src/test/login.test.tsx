import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { App } from "@/App";
import { API_BASE_PATH } from "@/lib/api";
import { jsonResponse, problemResponse, renderApp, stubFetch } from "@/test/utils";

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

describe("login flow", () => {
  it("signs in and lands on the overview", async () => {
    let signedIn = false;
    const fetchMock = stubFetch((input, init) => {
      const url = String(input);
      const method = init?.method ?? "GET";
      if (url.endsWith(`${API_BASE_PATH}/auth/me`)) {
        return signedIn
          ? jsonResponse(session)
          : problemResponse(401, { title: "Unauthorized" });
      }
      if (url.endsWith(`${API_BASE_PATH}/auth/login`) && method === "POST") {
        signedIn = true;
        return jsonResponse(session);
      }
      if (url.includes(`${API_BASE_PATH}/monitors`) && method === "GET") {
        return jsonResponse({ items: [], next_cursor: null });
      }
      return problemResponse(404, { title: "Not found" });
    });

    const user = userEvent.setup();
    renderApp(<App />, { route: "/login" });

    expect(await screen.findByRole("heading", { name: "Sign in to Statmon" })).toBeInTheDocument();

    await user.type(screen.getByLabelText("Email"), "owner@example.com");
    await user.type(screen.getByLabelText("Password"), "correct-horse");
    await user.click(screen.getByRole("button", { name: "Sign in" }));

    expect(await screen.findByRole("heading", { name: "Overview" })).toBeInTheDocument();

    await waitFor(() => {
      const loginCall = fetchMock.mock.calls.find(([input]) =>
        String(input).endsWith(`${API_BASE_PATH}/auth/login`),
      );
      expect(loginCall).toBeDefined();
      expect(loginCall?.[1]?.body).toBe(
        JSON.stringify({ email: "owner@example.com", password: "correct-horse" }),
      );
    });
  });

  it("shows the credential error returned by the API", async () => {
    stubFetch((input, init) => {
      const url = String(input);
      const method = init?.method ?? "GET";
      if (url.endsWith(`${API_BASE_PATH}/auth/me`)) {
        return problemResponse(401, { title: "Unauthorized" });
      }
      if (url.endsWith(`${API_BASE_PATH}/auth/login`) && method === "POST") {
        return problemResponse(401, { title: "Unauthorized", detail: "invalid credentials" });
      }
      return problemResponse(404, { title: "Not found" });
    });

    const user = userEvent.setup();
    renderApp(<App />, { route: "/login" });

    await screen.findByRole("heading", { name: "Sign in to Statmon" });
    await user.type(screen.getByLabelText("Email"), "owner@example.com");
    await user.type(screen.getByLabelText("Password"), "wrong-password");
    await user.click(screen.getByRole("button", { name: "Sign in" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("The email or password is incorrect.");
  });
});
