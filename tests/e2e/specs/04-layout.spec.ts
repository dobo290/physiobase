import { test, expect, Page } from "@playwright/test";
import { login } from "./helpers";

/**
 * Layoutprüfung der Formulare.
 *
 * Grenze dieser Prüfung: sie findet *abgeschnittenen* Inhalt (Text breiter als
 * seine Box, Platzhalter breiter als sein Feld) und *überdeckende* Geschwister.
 * Sie findet **keine** rein optischen Verschiebungen – die Checkbox-Fehlstellung
 * aus 0.26.3 hat sie nicht erkannt. Für solche Fälle braucht es einen
 * Bildvergleich.
 */

/** Öffnet alle <details>, damit die enthaltenen Felder messbar sind. */
async function openAllDetails(page: Page) {
  await page.evaluate(() => {
    for (const d of Array.from(document.querySelectorAll("details"))) d.open = true;
  });
}

type Result = { visible: number; problems: string[] };

async function measure(page: Page): Promise<Result> {
  return page.evaluate(() => {
    const problems: string[] = [];

    // Breite eines Textes in der Schrift eines Elements messen.
    const canvas = document.createElement("canvas");
    const ctx = canvas.getContext("2d")!;
    const textWidth = (el: Element, text: string) => {
      const cs = getComputedStyle(el);
      ctx.font = `${cs.fontStyle} ${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`;
      return ctx.measureText(text).width;
    };

    const isVisible = (el: Element) => {
      const r = el.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    };

    const label = (el: Element) => {
      const t = (el.textContent ?? "").trim().replace(/\s+/g, " ");
      return t.length > 40 ? t.slice(0, 40) + "…" : t;
    };

    // 1. Text läuft seitlich aus der Box.
    const boxed = "label, .savebar, .actions, td, dd, .checkline";
    for (const el of Array.from(document.querySelectorAll<HTMLElement>(boxed))) {
      if (!isVisible(el)) continue;
      if (el.scrollWidth > el.clientWidth + 1 && el.clientWidth > 0) {
        problems.push(`Überlauf ${el.scrollWidth}>${el.clientWidth}: ${label(el)}`);
      }
    }

    // 2. Platzhalter ist breiter als das Feld (wird abgeschnitten).
    for (const el of Array.from(document.querySelectorAll<HTMLInputElement>("input[placeholder]"))) {
      if (!isVisible(el) || !el.placeholder) continue;
      const cs = getComputedStyle(el);
      const inner =
        el.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight) -
        parseFloat(cs.borderLeftWidth) - parseFloat(cs.borderRightWidth);
      if (inner <= 0) continue;
      const need = textWidth(el, el.placeholder);
      if (need > inner + 1) {
        problems.push(
          `Platzhalter abgeschnitten (${Math.round(need)}>${Math.round(inner)}): "${el.placeholder}"`,
        );
      }
    }

    // 3. Zwei Geschwister im selben Raster überdecken sich.
    for (const el of Array.from(document.querySelectorAll<HTMLElement>("label, .checkline"))) {
      if (!isVisible(el)) continue;
      const r = el.getBoundingClientRect();
      for (const sib of Array.from(el.parentElement?.children ?? [])) {
        if (sib === el || !isVisible(sib)) continue;
        if (!(el.compareDocumentPosition(sib) & Node.DOCUMENT_POSITION_FOLLOWING)) continue;
        const s = sib.getBoundingClientRect();
        const overlapX = Math.min(r.right, s.right) - Math.max(r.left, s.left);
        const overlapY = Math.min(r.bottom, s.bottom) - Math.max(r.top, s.top);
        if (overlapX > 2 && overlapY > 2) {
          problems.push(`Überdeckung: "${label(el)}" ∩ "${label(sib)}"`);
        }
      }
    }

    const visible = Array.from(document.querySelectorAll(boxed)).filter(isVisible).length;
    return { visible, problems };
  });
}

/** Misst eine Seite und verlangt, dass überhaupt etwas gemessen wurde. */
async function check(page: Page, name: string, minVisible = 15) {
  await openAllDetails(page);
  const { visible, problems } = await measure(page);
  // Ein 404 oder eine Umleitung liefert fast keine Elemente – dann wäre ein
  // grünes Ergebnis wertlos.
  expect(visible, `${name}: nur ${visible} messbare Elemente – falsche Seite?`).toBeGreaterThanOrEqual(
    minVisible,
  );
  expect(problems, `${name}: ${problems.join(" | ")}`).toEqual([]);
}

/** Legt einen Patienten an und liefert die URL der neuen Akte. */
async function newPatient(page: Page, name: string): Promise<string> {
  await page.goto("/patienten");
  await page.getByLabel("Name").fill(name);
  await page.getByRole("button", { name: "Anlegen" }).click();
  await expect(page.getByRole("heading", { name, exact: false })).toBeVisible();
  const url = page.url();
  expect(url).toMatch(/\/patient\/\d+$/);
  return new URL(url).pathname;
}

for (const width of [1280, 900, 420, 360]) {
  test(`Layout ohne Abschneiden bei ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await login(page);

    const patient = await newPatient(page, `Layout ${width}`);
    const id = patient.split("/").pop()!;

    // Rezeptformular: die meisten Felder und alle Kontrollkästchen-Zeilen.
    await page.goto(`/patient/${id}/rezept/neu`);
    await expect(page.getByRole("heading", { name: /Neue Verordnung/ })).toBeVisible();
    await check(page, `Rezept ${width}`, 20);

    // Patientenstammdaten – erst aufklappen, sonst wird nichts gemessen.
    await page.goto(patient);
    await expect(page.locator("#befunde")).toBeVisible();
    await check(page, `Patient ${width}`, 30);

    // Dokument-Upload: die Felder stehen nicht in einem <label>, deshalb
    // prüft der Platzhalter-Teil diese Zeile.
    await expect(page.locator(".doc-form")).toBeVisible();
    await check(page, `Upload ${width}`, 30);

    // Exportauswahl mit den langen Erläuterungen.
    await page.goto(`/admin/patient/${id}/export`);
    await expect(page.getByRole("heading", { name: /Patientenexport/ })).toBeVisible();
    await check(page, `Export ${width}`, 10);

    // Einstellungen: das umfangreichste Formular im Adminbereich. Die Übersicht
    // /admin enthält keine Formulare und taugt für diese Prüfung nicht.
    await page.goto("/admin/einstellungen");
    await expect(page.getByRole("heading", { name: /Einstellungen/ })).toBeVisible();
    await check(page, `Einstellungen ${width}`, 15);
  });
}
