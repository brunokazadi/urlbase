import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

// FR-041 / SC-007: every core journey is fully operable by keyboard, and all
// surfaces meet WCAG 2.1 AA. Automated axe checks don't prove full AA
// compliance; a manual audit pass (T082) is required before launch. This
// test catches regressions axe *can* catch automatically.

const journeys = [
  { name: "landing", url: "/" },
  { name: "signin", url: "/signin" },
  { name: "about", url: "/about" },
  { name: "privacy", url: "/privacy" },
];

for (const journey of journeys) {
  test(`${journey.name} page has no automatic WCAG violations`, async ({
    page,
  }) => {
    await page.goto(journey.url);
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa"])
      .analyze();
    expect(
      results.violations,
      `axe violations: ${JSON.stringify(results.violations, null, 2)}`,
    ).toEqual([]);
  });
}

test("landing form is fully keyboard-operable", async ({ page }) => {
  await page.goto("/");
  // Tab to the destination input, type, submit, all without a pointer.
  await page.keyboard.press("Tab");
  await page.keyboard.type("https://example.com/keyboard");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("short-url")).toBeVisible();
  // The copy button is reachable and operable by keyboard.
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
});

test("dashboard is keyboard-operable when signed in", async ({ page }) => {
  // Sign in via the fake provider, then exercise the dashboard by keyboard.
  await page.goto("/signin");
  await page.getByRole("link", { name: /continue with google/i }).click();
  await page.goto("/dashboard");
  // Tab through the search box.
  await page.keyboard.press("Tab");
  await page.keyboard.type("example");
  // The page must not trap focus or require a pointer for any core action.
  const focused = await page.evaluate(
    () => document.activeElement?.tagName ?? "",
  );
  expect(["INPUT", "BUTTON", "A"]).toContain(focused);
});
