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

  const load = () => {
    if (data) return Promise.resolve(data);
    if (loading) return loading;
    loading = fetch("/api/quick", { headers: { Accept: "application/json" }, credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error("HTTP " + r.status))))
      .then((d) => {
        data = d;
        for (const sel of dlg.querySelectorAll('[data-quick="patients"]')) {
          fillSelect(sel, d.patients, { value: "", label: "Patient wählen …" });
        }
        for (const sel of dlg.querySelectorAll('[data-quick="therapists"]')) {
          fillSelect(sel, d.therapists, null);
        }
        for (const sel of dlg.querySelectorAll('[data-quick="therapist"]')) {
          fillSelect(sel, d.therapists, { value: "0", label: "—" });
        }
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
        // Ein geklickter Behandler wird allein vorausgewählt, sonst alle aktiven.
        for (const o of multi.options) {
          o.selected = want != null ? o.value === want : true;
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
    load()
      .then(() => {
        applyTherapist(options); // Behandler-Auswahl gibt es erst nach dem Laden
        const pane = paneOf(lastMode);
        const focus = pane.querySelector('[data-quick="patients"]') || pane.querySelector("input,select,button");
        if (focus) focus.focus();
      })
      .catch(() => {
        const hint = dlg.querySelector(".quick-hint");
        if (!hint) return;
        hint.textContent = "Patienten und Behandler konnten nicht geladen werden – bitte Seite neu laden.";
        hint.hidden = false;
      });
    return true;
  };

  window.quickOpen = openQuick;

  for (const t of tabs) {
    t.addEventListener("click", () => selectTab(t.dataset.quickTab));
  }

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
