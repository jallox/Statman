import { expect, test, type Page } from "@playwright/test";

const email = process.env.STATMAN_E2E_EMAIL ?? "admin@example.com";
const password = process.env.STATMAN_E2E_PASSWORD ?? "statman-e2e-password";
const viewerEmail = process.env.STATMAN_E2E_VIEWER_EMAIL ?? "";
const viewerPassword = process.env.STATMAN_E2E_VIEWER_PASSWORD ?? "";
const fixturePort = Number(process.env.STATMAN_E2E_FIXTURE_PORT ?? 8099);
const fixtureURL = process.env.STATMAN_E2E_FIXTURE_URL ?? `http://127.0.0.1:${fixturePort}/health`;

async function login(page: Page, username = email, secret = password) {
  await page.goto("/login");
  await page.getByLabel("Email", { exact: true }).fill(username);
  await page.getByLabel("Password", { exact: true }).fill(secret);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).not.toHaveURL(/\/login$/);
}

test("login, create an HTTP monitor, run a check and read the result", async ({ page }) => {
  await login(page);

  const name = `E2E monitor ${Date.now()}`;
  await page.goto("/monitors/new");
  await page.getByLabel("Name", { exact: true }).fill(name);
  await page.getByLabel("Check type", { exact: true }).selectOption("http");
  await page.getByRole("textbox", { name: /^URL/ }).fill(fixtureURL);
  await page.getByRole("button", { name: "Save monitor" }).click();

  await expect(page).toHaveURL(/\/monitors\/[0-9a-f-]+$/);
  await expect(page.getByRole("heading", { name })).toBeVisible();

  await page.getByRole("button", { name: "Run check now" }).click();
  await expect(page.getByText(/Check finished:\s*Up/i)).toBeVisible();
  await expect(page.getByText("Up", { exact: true }).first()).toBeVisible();

  await page.goto("/monitors");
  await expect(page.getByRole("link", { name }).first()).toBeVisible();
});

test("invalid monitor configuration surfaces a validation error", async ({ page }) => {
  await login(page);

  await page.goto("/monitors/new");
  await page.getByLabel("Name", { exact: true }).fill(`Invalid E2E monitor ${Date.now()}`);
  await page.getByLabel("Check type", { exact: true }).selectOption("http");
  await page.getByRole("textbox", { name: /^URL/ }).fill("ftp://example.com/health");
  await page.getByRole("button", { name: "Save monitor" }).click();

  await expect(page.getByText(/validation|invalid|fix the highlighted/i).first()).toBeVisible();
  await expect(page).toHaveURL(/\/monitors\/new$/);
});

test("viewer does not see write actions", async ({ page }) => {
  test.skip(!viewerEmail || !viewerPassword, "set STATMAN_E2E_VIEWER_EMAIL/PASSWORD to run RBAC");
  await login(page, viewerEmail, viewerPassword);

  await page.goto("/monitors");
  await expect(page.getByRole("heading", { name: /monitors/i })).toBeVisible();
  await expect(page.getByRole("link", { name: "New monitor" })).toHaveCount(0);
});

test("logout clears the session", async ({ page }) => {
  await login(page);
  await page.getByRole("button", { name: /sign out|logout/i }).click();
  await expect(page).toHaveURL(/\/login$/);

  await page.goto("/monitors");
  await expect(page).toHaveURL(/\/login$/);
});
