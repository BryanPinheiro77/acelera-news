import { defineConfig } from "@playwright/test";

// Isolated from the shared article fixture and user previews. Newsletter API
// responses in these presentation tests are explicitly simulated by each case.
export default defineConfig({
  testDir: "./e2e", testMatch: "newsletter.spec.ts", workers: 1, retries: 0,
  use: { baseURL: "http://127.0.0.1:3167", screenshot: "only-on-failure", trace: "retain-on-failure" },
  projects: [
    { name: "chromium", use: { browserName: "chromium" } },
    { name: "webkit", use: { browserName: "webkit" } },
  ],
  webServer: { command: "npm start -- --port 3167", url: "http://127.0.0.1:3167/newsletter", reuseExistingServer: false, env: { API_ORIGIN: "http://127.0.0.1:8187", SITE_URL: "http://127.0.0.1:3167" } },
});
