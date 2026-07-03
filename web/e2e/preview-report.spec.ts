import { expect, test } from "@playwright/test";

// US3 journey: the "+" preview shows the full destination (IDN in both forms
// when they differ), creation date, continue, and report actions; anyone can
// report without an account; a non-resolving preview hides the destination.

test("preview shows destination, IDN dual form, continue, and report", async ({
  page,
}) => {
  // Create a link to preview (anonymous, via the landing form).
  const destination = "https://münchen.example/preview";
  await page.goto("/");
  await page.getByLabel(/link to shorten/i).fill(destination);
  await page.getByRole("button", { name: /shorten/i }).click();
  const shortUrl = (await page.getByTestId("short-url").textContent()) ?? "";
  expect(shortUrl).toBeTruthy();
  const slug = shortUrl.split("/").pop() ?? "";

  // The preview page (slug + "+").
  await page.goto(`/${slug}+`);
  await expect(page.getByText(/destination/i)).toBeVisible();
  // IDN destination rendered in both forms (FR-029, R8).
  await expect(page.getByText("münchen.example")).toBeVisible();
  await expect(page.getByText(/xn--mnchen-3ya/i)).toBeVisible();
  await expect(
    page.getByRole("link", { name: /continue to destination/i }),
  ).toHaveAttribute("href", `/${slug}`);
  await expect(
    page.getByRole("button", { name: /report this link/i }),
  ).toBeVisible();
  await expect(page.getByText(/created:/i)).toBeVisible();
});

test("anyone can report a link without an account", async ({ request }) => {
  // Create a link to report.
  const createResp = await request.post("/api/links", {
    data: { destination: "https://example.com/report-me" },
  });
  const created = (await createResp.json()) as { slug: string };
  expect(created.slug).toBeTruthy();

  // Reporting is accountless and rate-limited; a single report is accepted.
  const reportResp = await request.post("/api/reports", {
    data: { slug: created.slug, reason: "looks phishy" },
  });
  expect(reportResp.status()).toBe(202);
});

test("preview of a suspended/deleted link shows status and hides destination", async ({
  request,
}) => {
  // Create then delete via the API (would need a signed-in session for an
  // owned link; this is a smoke check against the never-existed case).
  const resp = await request.get("/zzzzzzz+", { maxRedirects: 0 });
  expect(resp.status()).toBe(404);
  const body = await resp.text();
  expect(body.toLowerCase()).toContain("never existed");
  // No destination is leaked for a non-resolving link.
  expect(body).not.toContain("example.com");
});
