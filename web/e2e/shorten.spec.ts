import { expect, test } from "@playwright/test";

// US1 journey: paste → submit → copy in at most three actions (FR-011),
// under 10 seconds end to end (SC-001); the short link redirects with no
// cookies (FR-012).
test("first-time visitor shortens and copies in three actions under 10s", async ({
  page,
  context,
}) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  const started = Date.now();

  await page.goto("/");

  // Action 1: paste. Action 2: submit.
  const destination = `https://example.com/campaign?id=${Date.now()}`;
  await page.getByLabel(/link to shorten/i).fill(destination);
  await page.getByRole("button", { name: /shorten/i }).click();

  // The short link appears with the anonymous 30-day expiry stated,
  // naming the concrete date (FR-008), and a sign-in invitation.
  const shortLink = page.getByTestId("short-url");
  await expect(shortLink).toBeVisible();
  await expect(page.getByTestId("expiry-notice")).toContainText(
    /expires on \d{4}-\d{2}-\d{2}/i,
  );
  await expect(page.getByRole("link", { name: /sign in/i })).toBeVisible();

  // Action 3: copy.
  await page.getByRole("button", { name: /copy/i }).click();
  const elapsed = Date.now() - started;
  expect(elapsed, "SC-001: landing to copied link in under 10s").toBeLessThan(
    10_000,
  );

  const shortUrl = await shortLink.textContent();
  expect(shortUrl).toBeTruthy();
  const copied = await page.evaluate(() => navigator.clipboard.readText());
  expect(copied).toBe(shortUrl);

  // The short link lands on the destination via 302 with no cookies set.
  const resp = await page.request.get(shortUrl as string, {
    maxRedirects: 0,
  });
  expect(resp.status(), "ADR-004: temporary redirect, never 301").toBe(302);
  expect(resp.headers()["location"]).toBe(destination);
  expect(
    resp.headers()["set-cookie"],
    "FR-012: no cookies on redirect",
  ).toBeUndefined();
});

test("invalid input yields a specific, human-readable error", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByLabel(/link to shorten/i).fill("ftp://example.com/file");
  await page.getByRole("button", { name: /shorten/i }).click();
  await expect(page.getByRole("alert")).toContainText(/http/i);
});
