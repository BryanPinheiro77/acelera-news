import { defineConfig } from "@playwright/test";

const fixtureOrigin = "http://127.0.0.1:8082";
const webOrigin = "http://127.0.0.1:3100";

export default defineConfig({
  testDir: "./e2e",
  forbidOnly: Boolean(process.env.CI),
  workers: process.env.CI ? 2 : 1,
  retries: 0,
  reporter: "list",
  use: {
    baseURL: webOrigin,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "chromium", use: { browserName: "chromium" } },
    { name: "firefox", use: { browserName: "firefox" } },
    { name: "webkit", use: { browserName: "webkit" } },
  ],
  webServer: [
    {
      command: "go test -tags discoverybrowser ./internal/articles -run '^TestDiscoveryBrowserFixture$' -count=1 -v",
      cwd: "../api",
      url: `${fixtureOrigin}/readyz`,
      env: { ACELERA_E2E: "1" },
      timeout: 120_000,
      stdout: "pipe",
      gracefulShutdown: { signal: "SIGINT", timeout: 5_000 },
      reuseExistingServer: false,
    },
    {
      command: "npm start -- --port 3100",
      url: webOrigin,
      env: { API_ORIGIN: fixtureOrigin, SITE_URL: webOrigin },
      timeout: 30_000,
      reuseExistingServer: false,
    },
  ],
});
