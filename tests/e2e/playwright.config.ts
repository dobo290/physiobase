import { defineConfig, devices } from "@playwright/test";

// Läuft gegen die lokale Testinstanz auf 127.0.0.1:9918.
// Niemals gegen Live (9914) oder die öffentliche Demo (9916).
const baseURL = process.env.PHYSIOBASE_TEST_URL ?? "http://127.0.0.1:9918";

export default defineConfig({
  testDir: "./specs",
  timeout: 30_000,
  expect: { timeout: 5_000 },
  fullyParallel: false, // ein Konto, geteilte Datenbank
  workers: 1,
  retries: 0,
  reporter: [["list"], ["html", { open: "never", outputFolder: "report" }]],
  use: {
    baseURL,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "off",
    locale: "de-DE",
    timezoneId: "Europe/Berlin",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
