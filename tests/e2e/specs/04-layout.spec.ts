import { test, expect } from "@playwright/test";
import { login } from "./helpers";

/**
 * Prüft die Formulare auf Überlauf und Überdeckung. Ohne Sichtprüfung ist das die
 * einzige belastbare Messung: ein Element, dessen Inhalt breiter ist als seine
 * Box, läuft aus dem Raster; zwei sich schneidende Rechtecke überdecken sich.
 */
async function checkOverflow(page: import("@playwright/test").Page, name: string) {
  const problems = await page.evaluate(() => {
    const out: string[] = [];
    const els = Array.from(document.querySelectorAll<HTMLElement>("label, .savebar, .actions, td, dd"));
    for (const el of els) {
      // Text läuft seitlich aus der Box
      if (el.scrollWidth > el.clientWidth + 1 && el.clientWidth > 0) {
        const t = (el.textContent ?? "").trim().slice(0, 45);
        if (t) out.push(`Überlauf (${el.scrollWidth}>${el.clientWidth}): ${t}`);
      }
      // Geschwister im selben Raster überdecken sich
      const r = el.getBoundingClientRect();
      if (r.width === 0 || r.height === 0) continue;
      for (const sib of Array.from(el.parentElement?.children ?? [])) {
        if (sib === el) continue;
        const s = sib.getBoundingClientRect();
        if (s.width === 0 || s.height === 0) continue;
        const overlapX = Math.min(r.right, s.right) - Math.max(r.left, s.left);
        const overlapY = Math.min(r.bottom, s.bottom) - Math.max(r.top, s.top);
        if (overlapX > 2 && overlapY > 2 && el.compareDocumentPosition(sib) & Node.DOCUMENT_POSITION_FOLLOWING) {
          const t = (el.textContent ?? "").trim().slice(0, 35);
          const u = (sib.textContent ?? "").trim().slice(0, 35);
          out.push(`Überdeckung: "${t}" ∩ "${u}"`);
        }
      }
    }
    return out;
  });
  expect(problems, `${name}: ${problems.join(" | ")}`).toEqual([]);
}

for (const width of [1280, 900, 420]) {
  test(`Layout ohne Überlauf bei ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await login(page);

    // Rezeptformular (die meisten Felder und Checkboxen)
    await page.goto("/patienten");
    await page.getByLabel("Name").fill(`Layout ${width}`);
    await page.getByRole("button", { name: "Anlegen" }).click();
    await page.goto("/patient/1/rezept/neu");
    await checkOverflow(page, `Rezept ${width}`);

    // Patientenstammdaten
    await page.goto("/patient/1");
    await checkOverflow(page, `Patient ${width}`);

    // Exportauswahl mit den langen Erläuterungen
    await page.goto("/admin/patient/1/export");
    await checkOverflow(page, `Export ${width}`);

    // Adminbereich
    await page.goto("/admin");
    await checkOverflow(page, `Admin ${width}`);
  });
}
