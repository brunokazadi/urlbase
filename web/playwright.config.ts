import { defineConfig, devices } from "@playwright/test";

// e2e runs against the full local stack. PostgreSQL + Redis must already be
// up (make dev-stack && make migrate); the three services are started here.
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: false,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? "github" : "list",
  use: {
    baseURL: "http://localhost:3000",
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command: "go run ./cmd/apid",
      cwd: "..",
      url: "http://localhost:8081/healthz",
      reuseExistingServer: true,
      timeout: 120_000,
      env: {
        PUBLIC_BASE_URL: "http://localhost:8080",
        COOKIE_SECURE: "false",
      },
    },
    {
      command: "go run ./cmd/redirectd",
      cwd: "..",
      url: "http://localhost:8080/healthz",
      reuseExistingServer: true,
      timeout: 120_000,
      env: { PUBLIC_BASE_URL: "http://localhost:8080" },
    },
    {
      command: "npm run dev",
      url: "http://localhost:3000",
      reuseExistingServer: true,
      timeout: 120_000,
    },
  ],
});
