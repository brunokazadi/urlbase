import { expect, test } from "@playwright/test";

// FR-040 / SC-008: the privacy page must state exactly what is and is not
// collected, including the three disclosures the spec mandates. This is a
// content test — it guards against silent regression of the wording.
test("privacy page carries the three mandated disclosures", async ({
  page,
}) => {
  await page.goto("/privacy");

  // 1. Transient network addresses for rate limiting.
  await expect(
    page.getByText(/transient network addresses for rate limiting/i),
  ).toBeVisible();
  // 2. Non-personal click aggregates, kept indefinitely.
  await expect(
    page.getByText(/non-personal click aggregates, kept indefinitely/i),
  ).toBeVisible();
  // 3. Ban-enforcement account records retained.
  await expect(
    page.getByText(/disabled by the operator for abuse/i),
  ).toBeVisible();

  // The no-per-visitor-identifier guarantee is stated and not overclaimed.
  await expect(
    page.getByText(/no per-visitor identifier of any kind/i),
  ).toBeVisible();
  await expect(page.getByText(/never stored/i)).toBeVisible();

  // 002-user-auth: password-credential handling is disclosed (FR-040).
  await expect(
    page.getByText(/salted, deliberately slow bcrypt hash of it/i),
  ).toBeVisible();
  await expect(page.getByText(/never the plain-text password/i)).toBeVisible();
});

test("marketing pages are indexable; short-link paths are not", async ({
  request,
}) => {
  const home = await request.get("/");
  expect(home.headers()["x-robots-tag"] ?? "").not.toContain("noindex");

  // A short-link path (served by redirectd) carries noindex (SC-006).
  const slug = await request.get("/acty777", { maxRedirects: 0 });
  expect(slug.headers()["x-robots-tag"] ?? "").toContain("noindex");
});
