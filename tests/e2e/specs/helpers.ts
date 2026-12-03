import { Page, expect } from "@playwright/test";

export const ADMIN = {
  user: process.env.PHYSIOBASE_TEST_USER ?? "admin",
  pass: process.env.PHYSIOBASE_TEST_PASS ?? "testpass123",
};

/** Meldet sich an und wartet, bis das Dashboard steht. */
export async function login(page: Page): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("Benutzername").fill(ADMIN.user);
  await page.getByLabel("Passwort").fill(ADMIN.pass);
  await page.getByRole("button", { name: "Anmelden", exact: true }).click();
  await expect(page).not.toHaveURL(/\/login/);
}

/** Legt einen Patienten an und öffnet dessen Akte. */
export async function createPatient(page: Page, name: string): Promise<void> {
  await page.goto("/patienten");
  await page.getByLabel("Name").fill(name);
  await page.getByRole("button", { name: "Anlegen" }).click();
  await expect(page.getByRole("heading", { name, exact: false })).toBeVisible();
}
