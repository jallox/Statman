import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { App } from "@/App";
import { API_BASE_PATH } from "@/lib/api";
import { problemResponse, renderApp, stubFetch } from "@/test/utils";

describe("protected routes", () => {
  it("redirects unauthenticated visitors to the login page", async () => {
    let requestedMonitors = false;
    stubFetch((input) => {
      const url = String(input);
      if (url.endsWith(`${API_BASE_PATH}/auth/me`)) {
        return problemResponse(401, { title: "Unauthorized" });
      }
      if (url.includes(`${API_BASE_PATH}/monitors`)) {
        requestedMonitors = true;
      }
      return problemResponse(404, { title: "Not found" });
    });

    renderApp(<App />, { route: "/monitors" });

    expect(await screen.findByRole("heading", { name: "Sign in to Statmon" })).toBeInTheDocument();
    expect(requestedMonitors).toBe(false);
  });
});
