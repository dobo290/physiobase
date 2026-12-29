// Schnell-Anlage („+ Neu“): ein Dialog für Termin, Sperrzeit und Notiz.
// Funktioniert auf jeder Seite, weil er im Layout steckt. Die Auswahllisten
// (Patienten, Behandler) kommen erst beim ersten Öffnen über /api/quick.
// Ohne JavaScript bleiben die Links im Menü „+ Neu“ normale Verweise auf die
// Formulare der Terminseite.
(() => {
  "use strict";

  const dlg = document.getElementById("quick");
  if (!dlg || typeof dlg.showModal !== "function") return;

  const panes = Array.from(dlg.querySelectorAll("[data-quick-pane]"));
  const tabs = Array.from(dlg.querySelectorAll("[data-quick-tab]"));
  let data = null;          // Antwort von /api/quick
  let loading = null;       // laufendes Promise
  let lastMode = "termin";

  const paneOf = (mode) => panes.find((p) => p.dataset.quickPane === mode) || panes[0];
  const hint = dlg.querySelector(".quick-hint");
  const showHint = (message) => {
    if (!hint) return;
    hint.textContent = message;
    hint.hidden = !message;
  };
  const availabilityHint = (mode) => {
    if (!data) return "Patienten und Behandler werden geladen …";
    if (mode === "termin" && !data.patients.length) return "Es gibt noch keine Patienten. Lege zuerst einen Patienten an.";
    if (mode === "block" && !data.therapists.length) return "Es gibt noch keine Behandler. Lege zuerst einen Behandler an.";
    return "";
  };
  for (const button of dlg.querySelectorAll("[data-quick-submit]")) button.disabled = true;

  const fillSelect = (sel, items, first) => {
    if (!sel || sel.dataset.filled === "1") return;
    while (sel.options.length) sel.remove(0);
    if (first) {
      const o = document.createElement("option");
      o.value = first.value;
      o.textContent = first.label;
      sel.appendChild(o);
    }
    for (const it of items) {
      const o = document.createElement("option");
      o.value = String(it.id);
      o.textContent = it.name;
      sel.appendChild(o);
    }
    sel.dataset.filled = "1";
  };

  const fillTherapistChecks = (box, items) => {
    if (!box || box.dataset.filled === "1") return;
    box.replaceChildren();
    for (const it of items) {
      const label = document.createElement("label");
      const input = document.createElement("input");
      input.type = "checkbox";
      input.name = "therapists";
      input.value = String(it.id);
      input.checked = true;
      label.append(input, document.createTextNode(" " + it.name));
      box.appendChild(label);
    }
    box.dataset.filled = "1";
  };

  const load = () => {
    if (data) return Promise.resolve(data);
    if (loading) return loading;
    loading = fetch("/api/quick", { headers: { Accept: "application/json" }, credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error("HTTP " + r.status))))
      .then((d) => {
        data = d;
        for (const sel of dlg.querySelectorAll('[data-quick="patients"]')) {
          fillSelect(sel, d.patients, { value: "", label: sel.dataset.firstLabel || "Patient wählen …" });
        }
        for (const box of dlg.querySelectorAll('[data-quick="therapists"]')) {
          fillTherapistChecks(box, d.therapists);
        }
        for (const sel of dlg.querySelectorAll('[data-quick="therapist"]')) {
          fillSelect(sel, d.therapists, { value: "0", label: sel.dataset.firstLabel || "— alle" });
        }
        for (const button of dlg.querySelectorAll("[data-quick-submit]")) button.disabled = false;
        const appointmentButton = paneOf("termin").querySelector("[data-quick-submit]");
        const blockButton = paneOf("block").querySelector("[data-quick-submit]");
        if (!d.patients.length && appointmentButton) appointmentButton.disabled = true;
        if (!d.therapists.length && blockButton) blockButton.disabled = true;
        showHint(availabilityHint(lastMode));
        return d;
      })
      .catch((err) => {
        loading = null; // nächstes Mal erneut versuchen
        throw err;
      });
    return loading;
  };

  const setVal = (root, key, value) => {
    for (const el of root.querySelectorAll(`[data-quick="${key}"]`)) el.value = value;
  };

  const selectTab = (mode) => {
    lastMode = mode;
    for (const t of tabs) t.setAttribute("aria-selected", String(t.dataset.quickTab === mode));
    for (const p of panes) p.hidden = p.dataset.quickPane !== mode;
    if (data) showHint(availabilityHint(mode));
  };

  // Werte in allen Panes setzen, damit ein Wechsel des Reiters sie behält.
  const applyWhen = (opts) => {
    const date = opts.date || (data && data.defaults.date) || "";
    const time = opts.time || (data && data.defaults.time) || "";
    const duration = opts.duration || (data && data.defaults.duration) || 30;
    const dateTo = opts.dateTo || date;
    for (const p of panes) {
      setVal(p, "date", date);
      setVal(p, "date_to", dateTo);
      setVal(p, "time", time);
      setVal(p, "duration", String(duration));
      if (opts.type) setVal(p, "type", opts.type);
    }
  };

  const applyTherapist = (opts) => {
    const want = opts.therapist != null ? String(opts.therapist) : null;
    for (const p of panes) {
      const single = p.querySelector('[data-quick="therapist"]');
      if (single) {
        if (want != null) single.value = want;
        else if (data && data.defaults.therapist) single.value = String(data.defaults.therapist);
      }
      const multi = p.querySelector('[data-quick="therapists"]');
      if (multi) {
        // Nur eine bekannte Behandler-ID wird einzeln vorausgewählt. „Ohne
        // Behandler“ (0) oder eine unbekannte ID bedeutet: alle aktiven.
        const known = want != null && data && data.therapists.some((t) => String(t.id) === want);
        for (const input of multi.querySelectorAll('input[name="therapists"]')) {
          input.checked = known ? input.value === want : true;
        }
      }
    }
  };

  const openQuick = (mode, opts) => {
    if (!dlg.isConnected) return false;
    const options = opts || {};
    selectTab(mode || "termin");
    applyWhen(options);
    applyTherapist(options);
    if (!dlg.open) dlg.showModal();
    showHint(data ? "" : "Patienten und Behandler werden geladen …");
    load()
      .then(() => {
        applyTherapist(options); // Behandler-Auswahl gibt es erst nach dem Laden
        showHint(availabilityHint(lastMode));
        const pane = paneOf(lastMode);
        const search = pane.querySelector("[data-patient-search]");
        if (search) {
          search.value = "";
          search.dispatchEvent(new Event("input", { bubbles: true }));
        }
        const focus = search || pane.querySelector('[data-quick="patients"]') || pane.querySelector("input,select,button");
        if (focus) focus.focus();
      })
      .catch(() => {
        showHint("Patienten und Behandler konnten nicht geladen werden – bitte Seite neu laden.");
      });
    return true;
  };

  window.quickOpen = openQuick;

  for (const t of tabs) {
    t.addEventListener("click", () => selectTab(t.dataset.quickTab));
  }

  for (const btn of dlg.querySelectorAll("[data-quick-close]")) {
    btn.addEventListener("click", () => dlg.close("abbrechen"));
  }
  dlg.addEventListener("click", (evt) => {
    if (evt.target === dlg) dlg.close("abbrechen");
  });

  // Checkboxen lassen sich einzeln anklicken; Shift-Klick markiert zusätzlich
  // den Bereich zwischen der letzten und der aktuellen Auswahl.
  const lastCheck = new WeakMap();
  document.addEventListener("click", (evt) => {
    const input = evt.target.closest && evt.target.closest('input[type="checkbox"]');
    const group = input && input.closest("[data-shift-checklist]");
    if (!group) return;
    const boxes = Array.from(group.querySelectorAll('input[type="checkbox"]'));
    const index = boxes.indexOf(input);
    if (index < 0) return;
    const previous = lastCheck.get(group);
    if (evt.shiftKey && previous != null) {
      evt.preventDefault();
      const from = Math.min(previous, index);
      const to = Math.max(previous, index);
      // Checkboxen setzen ihren Zustand vor dem click-Handler; bei preventDefault
      // wird das rückgängig gemacht. Deshalb den Bereich im Microtask markieren.
      queueMicrotask(() => {
        for (let i = from; i <= to; i++) boxes[i].checked = true;
      });
    }
    lastCheck.set(group, index);
  });

  // Menü „+ Neu“ in der Seitenleiste und „+ Termin“ im Kalenderkopf.
  // Links können Datum/Uhrzeit/Behandler über data-quick-* mitgeben.
  for (const link of document.querySelectorAll("a[data-quick]")) {
    link.addEventListener("click", (evt) => {
      if (evt.metaKey || evt.ctrlKey || evt.shiftKey || evt.button !== 0) return;
      const mode = link.dataset.quick;
      if (mode !== "termin" && mode !== "block" && mode !== "notiz") return;
      const opts = {};
      if (link.dataset.quickDate) opts.date = link.dataset.quickDate;
      if (link.dataset.quickTime) opts.time = link.dataset.quickTime;
      if (link.dataset.quickTherapist) opts.therapist = link.dataset.quickTherapist;
      if (openQuick(mode, opts)) evt.preventDefault();
    });
  }

  // Nach dem Absenden schließt der Browser die Seite ohnehin neu – kein Aufräumen nötig.
})();
