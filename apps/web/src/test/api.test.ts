import { afterEach, describe, expect, it } from "vitest";
import { ApiError, api, setCsrfToken } from "@/lib/api";
import { problemResponse, stubFetch } from "@/test/utils";

describe("api client", () => {
  afterEach(() => {
    setCsrfToken(null);
  });

  it("maps RFC 7807 validation errors to field errors", async () => {
    stubFetch(() =>
      problemResponse(422, {
        title: "Validation failed",
        detail: "The request body is invalid.",
        type: "https://statman.dev/errors/validation",
        errors: [
          { field: "email", detail: "Enter a valid email address." },
          { field: "password", detail: "Must be at least 8 characters." },
        ],
      }),
    );

    let caught: unknown;
    try {
      await api.auth.login({ email: "nope", password: "short" });
    } catch (error) {
      caught = error;
    }

    expect(caught).toBeInstanceOf(ApiError);
    const apiError = caught as ApiError;
    expect(apiError.status).toBe(422);
    expect(apiError.title).toBe("Validation failed");
    expect(apiError.detail).toBe("The request body is invalid.");
    expect(apiError.fieldErrors).toEqual({
      email: "Enter a valid email address.",
      password: "Must be at least 8 characters.",
    });
  });

  it("sends the CSRF token on mutations", async () => {
    setCsrfToken("csrf-123");
    const fetchMock = stubFetch(() => problemResponse(401, { title: "Unauthorized" }));

    await expect(api.auth.login({ email: "owner@example.com", password: "secret" })).rejects.toBeInstanceOf(
      ApiError,
    );

    const headers = fetchMock.mock.calls[0]?.[1]?.headers as Headers;
    expect(headers.get("X-CSRF-Token")).toBe("csrf-123");
    expect(headers.get("Content-Type")).toBe("application/json");
  });

  it("does not expose infrastructure details in the message", async () => {
    stubFetch(() => problemResponse(500, { title: "Internal Server Error" }));

    await expect(api.settings.get()).rejects.toMatchObject({
      status: 500,
      message: "Internal Server Error",
    });
  });
});
