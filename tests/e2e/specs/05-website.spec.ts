import { test, expect } from "@playwright/test";
import { login } from "./helpers";

test("Private Vorschau aktualisiert sich ohne Speichern", async ({ page }) => {
  await login(page);
  await page.goto("/admin/website");
  const editor = page.locator("#website-inhalt");
  const original = await editor.inputValue();
  const frame = page.frameLocator('iframe[name="website-preview"]');
  await expect(frame.locator("h1")).toBeVisible();
  await editor.fill("## Vorschautest\n\n**Nur lokal geprüft**");
  await expect(frame.locator("strong", { hasText: "Nur lokal geprüft" })).toBeVisible();
  await page.getByRole("button", { name: "Handybreite" }).click();
  await expect(page.locator("iframe.phone")).toHaveCSS("max-width", "390px");
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  page.once("dialog", dialog => dialog.accept());
  await page.reload();
  await expect(editor).toHaveValue(original);
});
