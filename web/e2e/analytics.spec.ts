import { expect, test } from "@playwright/test";

// US4 journey: a fresh click is visible in the owner's analytics within a
// minute (FR-037/SC-010); a zero-click link shows zeroed windows (FR-033);
// the clicking browser retains no cookie/identifier (FR-035).

test("fresh click appears in analytics within a minute", async ({
  page,
  request,
  context,
}) => {
  // Sign in and create a link (fake provider).
  await page.goto("/signin");
  await page.getByRole("link", { name: /continue with google/i }).click();
  await page.goto("/");
  const destination = `https://example.com/analytics?id=${Date.now()}`;
  await page.getByLabel(/link to shorten/i).fill(destination);
  await page.getByRole("button", { name: /shorten/i }).click();
  const shortUrl = (await page.getByTestId("short-url").textContent()) ?? "";
  const slug = shortUrl.split("/").pop() ?? "";
  expect(slug).toBeTruthy();

  // A fresh browser session clicks the link — no cookies set (FR-012).
  const clickResp = await request.get(shortUrl, { maxRedirects: 0 });
  expect(clickResp.status()).toBe(302);
  expect(clickResp.headers()["set-cookie"]).toBeUndefined();
  const cookies = await context.cookies();
  expect(
    cookies.filter(
      (c) => !["urlbase_session", "urlbase_csrf"].includes(c.name),
    ),
  ).toEqual([]);

  // The owner sees the click in analytics within a minute (FR-037).
  const deadline = Date.now() + 60_000;
  let lifetime = -1;
  while (Date.now() < deadline) {
    const resp = await request.get(`/api/links/${slug}/analytics?window=7d`);
    if (resp.ok()) {
      const body = (await resp.json()) as { total_clicks_lifetime: number };
      lifetime = body.total_clicks_lifetime;
      if (lifetime > 0) break;
    }
    await page.waitForTimeout(2_000);
  }
  expect(
    lifetime,
    "fresh click not visible within 60s (FR-037)",
  ).toBeGreaterThan(0);
});

test("zero-click link shows zeroed windows, not an error", async ({
  page,
  request,
}) => {
  await page.goto("/signin");
  await page.getByRole("link", { name: /continue with google/i }).click();
  await page.goto("/");
  await page
    .getByLabel(/link to shorten/i)
    .fill(`https://example.com/zero-click?id=${Date.now()}`);
  await page.getByRole("button", { name: /shorten/i }).click();
  const shortUrl = (await page.getByTestId("short-url").textContent()) ?? "";
  const slug = shortUrl.split("/").pop() ?? "";

  const resp = await request.get(`/api/links/${slug}/analytics?window=7d`);
  expect(resp.status()).toBe(200);
  const body = (await resp.json()) as {
    total_clicks_lifetime: number;
    by_source: unknown[];
  };
  expect(body.total_clicks_lifetime).toBe(0);
  expect(body.by_source).toEqual([]);
});
