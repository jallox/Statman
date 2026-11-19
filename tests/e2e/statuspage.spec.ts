import { expect, test } from "@playwright/test";

const slug = process.env.STATMAN_E2E_STATUS_SLUG ?? "status";

test.describe("public status page", () => {
  test.skip(process.env.STATMAN_E2E_SKIP_STATUSPAGE === "1", "public status page scenario disabled");

  test("renders the HTML status page with components and uptime", async ({ page }) => {
    const response = await page.goto(`/status/${slug}`);
    expect(response?.status()).toBe(200);
    await expect(page.locator("h1")).toBeVisible();
    await expect(page.locator("body")).toContainText(/operational|degraded|outage|unknown/i);
  });

  test("exposes the JSON representation", async ({ request }) => {
    const response = await request.get(`/status/${slug}.json`);
    expect(response.status()).toBe(200);
    const payload = await response.json();
    expect(payload.slug).toBe(slug);
    expect(payload).toHaveProperty("components");
    expect(Array.isArray(payload.components)).toBeTruthy();
  });
});
