import { expect, test } from "@playwright/test";

// 002-user-auth e2e: the register → logout → login journey, the back-button
// protection (FR-011), the SC-001/SC-002 timing budgets, and specific vs.
// generic error rendering (FR-002/003/008/009/012).
//
// Precondition: the full stack runs (make dev-stack && make migrate); the
// three services are started by playwright.config.ts. Email/password auth
// needs no fake OAuth provider.

test.describe.configure({ mode: "serial" });

// Unique email per run so reruns against the persistent local DB don't collide
// on the UNIQUE(email) constraint.
const email = `e2e-${Date.now()}@example.com`;
const password = "correct-horse-7";

test("register lands on the dashboard signed in (SC-001 ≤30s)", async ({
  page,
}) => {
  const start = Date.now();
  await page.goto("/register");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").first().fill(password);
  await page.getByRole("button", { name: /create account/i }).click();

  await expect(page).toHaveURL(/\/dashboard/);
  await expect(
    page.getByRole("heading", { name: /your links/i }),
  ).toBeVisible();
  const elapsed = (Date.now() - start) / 1000;
  expect(elapsed).toBeLessThan(30); // SC-001
});

test("bad email format is a specific error at registration (FR-002)", async ({
  page,
}) => {
  await page.goto("/register");
  // "a@b" passes the browser's native type=email check but fails the
  // server's dot-in-domain rule, so the server's bad_email_format error
  // surfaces (FR-002).
  await page.getByLabel("Email").fill("a@b");
  await page.getByLabel("Password").first().fill(password);
  await page.getByRole("button", { name: /create account/i }).click();
  await expect(page.locator('p[role="alert"]')).toContainText(
    /valid email address/i,
  );
});

test("weak password is a specific error at registration (FR-003)", async ({
  page,
}) => {
  await page.goto("/register");
  await page.getByLabel("Email").fill(`weak-${Date.now()}@example.com`);
  await page.getByLabel("Password").first().fill("short");
  await page.getByRole("button", { name: /create account/i }).click();
  await expect(page.locator('p[role="alert"]')).toContainText(
    /at least 8 characters/i,
  );
});

test("logout ends the session and the back button cannot bypass it (FR-010/011)", async ({
  page,
}) => {
  // Re-establish the session (the prior subtests each used a fresh context).
  await page.goto("/register");
  await page.getByLabel("Email").fill(`out-${Date.now()}@example.com`);
  await page.getByLabel("Password").first().fill(password);
  await page.getByRole("button", { name: /create account/i }).click();
  await expect(page).toHaveURL(/\/dashboard/);

  // Sign out via the dashboard control (T028). The dashboard reads the
  // double-submit CSRF token from document.cookie and posts to /auth/logout.
  const logoutStatus = await page.evaluate(async () => {
    const csrf = document.cookie.match(/urlbase_csrf=([^;]+)/)?.[1] ?? "";
    const resp = await fetch("/auth/logout", {
      method: "POST",
      headers: { "X-CSRF-Token": csrf },
    });
    return resp.status;
  });
  expect(logoutStatus).toBe(204);
  await page.goto("/");
  await expect(page).toHaveURL(/\/$/);

  // Back button must not reveal the authenticated dashboard (FR-011).
  await page.goBack();
  // The dashboard redirects unauthenticated requests to /signin.
  await expect(page).toHaveURL(/\/(signin|login|register)/);
});

test("login lands on the dashboard (SC-002 ≤15s)", async ({ page }) => {
  const start = Date.now();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").first().fill(password);
  await page.getByRole("button", { name: /^sign in$/i }).click();

  await expect(page).toHaveURL(/\/dashboard/);
  const elapsed = (Date.now() - start) / 1000;
  expect(elapsed).toBeLessThan(15); // SC-002
});

test("wrong password renders the generic message (FR-008/009/012)", async ({
  page,
}) => {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").first().fill("wrong-password-1");
  await page.getByRole("button", { name: /^sign in$/i }).click();
  await expect(page.locator('p[role="alert"]')).toContainText(
    /didn't match an account/i,
  );
});
