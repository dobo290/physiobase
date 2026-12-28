import { test, expect } from "@playwright/test";
import { login } from "./helpers";

// Roadmap-Punkt „Browser end-to-end tests": die Testsuche im Befund ist reines
// JavaScript (fetch + Vorschlagsliste) und wird von HTTP-Tests nicht erfasst.
test("Testsuche im Befund zeigt Vorschläge", async ({ page }) => {
  await login(page);
  await page.goto("/patienten");
  await page.getByLabel("Name").fill("Suchpatient");
  await page.getByRole("button", { name: "Anlegen" }).click();
  await page.getByRole("button", { name: "+ Erstbefund", exact: true }).click();

  const feld = page.locator("#test-search");
  await expect(feld).toBeVisible();
  await feld.fill("Berg");
  // Die Vorschlagsliste wird per fetch gefüllt.
  await expect(page.locator("#test-suggest")).toBeVisible();
  await expect(page.locator("#test-suggest li").first()).toContainText(/berg/i);
});
