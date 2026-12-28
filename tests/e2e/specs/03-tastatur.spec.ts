import { test, expect } from "@playwright/test";
import { login } from "./helpers";

// Strg+S speichert den Befund — reine Tastaturbedienung, im Roadmap-Punkt
// ausdrücklich als ungetestet genannt.
test("Strg+S speichert den Befund", async ({ page }) => {
  await login(page);
  await page.goto("/patienten");
  await page.getByLabel("Name").fill("Tastaturpatient");
  await page.getByRole("button", { name: "Anlegen" }).click();
  await page.getByRole("button", { name: "+ Erstbefund", exact: true }).click();
  await expect(page.locator("#befund-form")).toBeVisible();

  const url = page.url();
  await page.keyboard.press("Control+s");
  // Nach dem Speichern steht "Gespeichert." über dem Formular.
  await expect(page.getByText("Gespeichert.")).toBeVisible({ timeout: 10_000 });
  expect(page.url()).toContain(url.split("/").pop()!);
});
