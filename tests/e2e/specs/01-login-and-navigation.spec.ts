import { test, expect } from "@playwright/test";
import { login, createPatient } from "./helpers";

// Grundlage: Anmeldung, Patientenakte, Seitenleiste — beweist, dass die
// Navigation ohne JavaScript-Zusätze funktioniert.
test("Anmeldung führt zum Dashboard", async ({ page }) => {
  await login(page);
  await expect(page).toHaveURL("/");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
});

test("Patient anlegen und Akte öffnen", async ({ page }) => {
  await login(page);
  await createPatient(page, "E2E Testpatient");
  await expect(page.locator("#befunde")).toBeVisible();
  await expect(page.locator("#verordnungen")).toBeVisible();
});

test("Falsches Passwort bleibt auf der Anmeldeseite", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Benutzername").fill("admin");
  await page.getByLabel("Passwort").fill("definitiv-falsch");
  await page.getByRole("button", { name: "Anmelden", exact: true }).click();
  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByRole("alert")).toBeVisible();
});
