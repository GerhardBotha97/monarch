import { expect, test, type Page } from "@playwright/test";

const email = process.env.MONARCH_E2E_EMAIL ?? "admin@monarch.local";
const password = process.env.MONARCH_E2E_PASSWORD ?? "monarch-dev-password-change-me";

async function signIn(page: Page) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: /sign in/i }).click();
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
}

test("unauthenticated visitors are redirected to login", async ({ page }) => {
  await page.goto("/");
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByRole("heading", { name: "Sign in to Monarch" })).toBeVisible();
});

test("administrator can inspect the Strix registry", async ({ page }) => {
  await signIn(page);
  await expect(page.getByText("Operational").first()).toBeVisible();
  await expect(page.getByRole("heading", { name: "Registered tools" })).toBeVisible();

  await page.screenshot({ path: "test-results/overview.png", fullPage: true });

  await page.getByRole("link", { name: "Tool Registry" }).click();
  await expect(page.getByRole("heading", { name: "Tool Registry" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Strix" })).toBeVisible();

  await page.getByRole("link", { name: "Strix" }).click();
  await expect(page.getByRole("heading", { name: "Strix" })).toBeVisible();
  await expect(page.getByText("Documentation pending validation")).toBeVisible();
  await expect(page.getByText("Version history")).toBeVisible();

  await page.screenshot({ path: "test-results/strix-detail.png", fullPage: true });

  await page.getByRole("link", { name: "Audit Logs" }).click();
  await expect(page.getByRole("heading", { name: "Audit Logs" })).toBeVisible();
  await expect(page.getByText("auth.login").first()).toBeVisible();

  await page.getByRole("link", { name: "System" }).click();
  await expect(page.getByRole("heading", { name: "System" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Change password" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Active sessions" })).toBeVisible();
  await page.screenshot({ path: "test-results/system.png", fullPage: true });
});

test("mobile navigation reaches the registry without horizontal overflow", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);

  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow).toBeLessThanOrEqual(1);

  await page.screenshot({ path: "test-results/mobile-overview.png", fullPage: true });

  await page.getByRole("button", { name: "Open navigation" }).click();
  await page.getByRole("link", { name: "Tool Registry" }).click();
  await expect(page.getByRole("heading", { name: "Tool Registry" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Strix" })).toBeVisible();
  await page.screenshot({ path: "test-results/mobile-tools.png", fullPage: true });
});

test("administrator can navigate every implemented control-plane page", async ({ page }) => {
  await signIn(page);
  const pages: Array<[string, string]> = [
    ["Runs", "Runs"],
    ["Lab", "Adversarial Lab"],
    ["Reports", "Reports"],
    ["Engagements", "Engagements"],
    ["Policies & Allowlists", "Policies & Allowlists"],
    ["Users & Roles", "Users & Roles"],
    ["Service Accounts", "Service Accounts"],
    ["API Keys", "API Keys"],
    ["Settings", "Settings"],
    ["System", "System"],
  ];
  for (const [link, heading] of pages) {
    await page.getByRole("link", { name: link, exact: true }).click();
    await expect(page.getByRole("heading", { name: heading, exact: true })).toBeVisible();
  }
  await page.screenshot({ path: "test-results/system.png", fullPage: true });
});
