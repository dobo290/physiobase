// Verordnungsabhängige Mehrfachauswahl abrechenbarer Maßnahmen, Einheiten je Maßnahme
// und automatische Vorbelegung von Behandlungsart, Dauer, Kostenträger und Ort.
(() => {
  document.querySelectorAll("[data-rx-select]").forEach((rx) => {
    const form = rx.closest("form");
    const picker = form?.querySelector("[data-measure-picker]");
    if (!picker) return;
    const syncChoice = (choice, hidden) => {
      const input = choice.querySelector("[data-measure-choice]");
      const units = choice.querySelector("[data-measure-units]");
      choice.hidden = hidden;
      if (input) {
        input.disabled = hidden;
        if (hidden) input.checked = false;
      }
      if (units) {
        units.disabled = hidden || !(input && input.checked);
      }
    };
    const sync = (prefill) => {
      let visibleCount = 0;
      let checkedVisible = 0;
      picker.querySelectorAll(".measure-choice[data-prescription]").forEach((choice) => {
        const hidden = choice.dataset.prescription !== rx.value;
        syncChoice(choice, hidden);
        if (!hidden) {
          visibleCount++;
          const input = choice.querySelector("[data-measure-choice]");
          if (input && input.checked) checkedVisible++;
        }
      });
      // Bei aktiver Vorbelegung (Termin-Neuanlage) alle Maßnahmen der neu gewählten
      // Verordnung anhaken und Behandlungsart, Dauer, Kostenträger und Hausbesuch übernehmen.
      if (prefill && rx.hasAttribute("data-rx-prefill") && rx.value !== "0") {
        if (visibleCount > 0 && checkedVisible === 0) {
          picker.querySelectorAll(".measure-choice[data-prescription]").forEach((choice) => {
            if (choice.dataset.prescription === rx.value) {
              const input = choice.querySelector("[data-measure-choice]");
              if (input) input.checked = true;
              syncChoice(choice, false);
            }
          });
        }
        const opt = rx.selectedOptions && rx.selectedOptions[0];
        if (opt && form) {
          if (opt.dataset.title) {
            form.querySelectorAll('input[name$=".title"], input[name="title"]').forEach((el) => {
              el.value = opt.dataset.title;
            });
          }
          if (opt.dataset.duration) {
            form.querySelectorAll('input[name$=".duration"], input[name="duration"]').forEach((el) => {
              el.value = opt.dataset.duration;
            });
          }
          if (opt.dataset.payer) {
            const payerEl = form.querySelector('input[name="payer"]');
            if (payerEl) payerEl.value = opt.dataset.payer;
          }
          if (opt.dataset.houseVisit === "1") {
            const locEl = form.querySelector('input[name="location"]');
            if (locEl && !locEl.value) locEl.value = "Hausbesuch";
          }
        }
      }
    };
    picker.addEventListener("change", (evt) => {
      const choice = evt.target.closest && evt.target.closest(".measure-choice[data-prescription]");
      if (choice) syncChoice(choice, choice.hidden);
    });
    rx.addEventListener("change", () => sync(true));
    sync(false);
  });
})();

// Qualifikationsprüfung bei der Terminbuchung: zertifikatspflichtige Behandlungsarten
// filtern bei zertifikatspflichtigen Kostenträgern (GKV, BG, Bundeswehr) auf Behandler
// mit gültigem (nicht abgelaufenem) Zertifikat; bei Privat/Selbstzahler bleiben alle
// wählbar und qualifizierte Behandler werden als Hinweis angezeigt.
(() => {
  "use strict";
  document.querySelectorAll("[data-licence-meta]").forEach((wrap) => {
    let meta = null;
    try {
      meta = JSON.parse(wrap.dataset.licenceMeta || "{}");
    } catch {
      return;
    }
    if (!meta || !Array.isArray(meta.types) || !meta.types.length) return;
    const form = wrap.closest("form");
    if (!form) return;
    const hint = wrap.querySelector("[data-licence-hint]");

    const detectPayerKind = () => {
      const payerInput = form.querySelector('input[name="payer"]');
      const raw = (payerInput ? payerInput.value : "").toLowerCase();
      if (raw.includes("bg") || raw.includes("unfall")) return "bg";
      if (raw.includes("bundeswehr") || raw.includes("heilfürsorge")) return "bundeswehr";
      if (raw.includes("beihilfe")) return "beihilfe";
      if (raw.includes("privat")) return "private";
      if (raw.includes("selbstzahler")) return "self";
      if (raw.includes("gkv")) return "gkv";
      return "gkv";
    };

    const matchType = (text) => {
      const lower = (text || "").toLowerCase();
      if (!lower.trim()) return null;
      for (const tt of meta.types) {
        if (!tt.required) continue;
        if (tt.name && lower.includes(tt.name.toLowerCase())) return tt;
        if (tt.abbr && tt.abbr.length >= 2) {
          const esc = tt.abbr.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
          if (new RegExp("(^|[^a-zäöüß])" + esc.toLowerCase() + "([^a-zäöüß]|$)").test(lower)) return tt;
        }
      }
      return null;
    };

    const applyFilter = () => {
      const titleInputs = Array.from(form.querySelectorAll('input[name$=".title"], input[name="title"]'));
      const firstTitle = titleInputs.length ? titleInputs[0].value : "";
      const matched = matchType(firstTitle);
      const payerKind = detectPayerKind();
      const payerRequires = Boolean(meta.payers && meta.payers[payerKind]);
      const selects = Array.from(form.querySelectorAll('select[name$=".therapist"], select[name="therapist"]'));

      if (!matched) {
        for (const sel of selects) {
          for (const opt of sel.options) opt.disabled = false;
        }
        if (hint) {
          hint.hidden = true;
          hint.textContent = "";
          hint.className = "licence-hint";
        }
        return;
      }

      const qualifiedNames = [];
      let qualifiedCount = 0;
      const firstSelect = selects[0];
      if (firstSelect) {
        for (const opt of firstSelect.options) {
          if (!opt.value || opt.value === "0") continue;
          const list = (meta.therapists && meta.therapists[opt.value]) || [];
          if (list.includes(matched.id)) {
            qualifiedCount++;
            qualifiedNames.push(opt.textContent.trim());
          }
        }
      }

      for (const sel of selects) {
        for (const opt of sel.options) {
          if (!opt.value || opt.value === "0") {
            opt.disabled = false;
            continue;
          }
          const list = (meta.therapists && meta.therapists[opt.value]) || [];
          const ok = list.includes(matched.id);
          opt.disabled = payerRequires && !ok;
          if (opt.disabled && opt.selected) sel.value = "0";
        }
      }

      if (!hint) return;
      hint.hidden = false;
      if (payerRequires) {
        if (qualifiedCount === 0) {
          hint.className = "licence-hint error";
          hint.textContent = "Kein aktiver Behandler mit gültiger Qualifikation für „" + matched.name + "“ hinterlegt (für diesen Kostenträger erforderlich).";
        } else {
          hint.className = "licence-hint muted";
          hint.textContent = "Zertifikatspflichtig („" + matched.name + "“): Auswahl auf qualifizierte Behandler gefiltert (" + qualifiedNames.join(", ") + ").";
        }
      } else {
        hint.className = "licence-hint muted";
        hint.textContent = qualifiedCount > 0
          ? "Keine Zertifikatspflicht für diesen Kostenträger. Qualifiziert für „" + matched.name + "“: " + qualifiedNames.join(", ") + "."
          : "Keine Zertifikatspflicht für diesen Kostenträger (derzeit kein Zertifikat für „" + matched.name + "“ hinterlegt).";
      }
    };

    form.addEventListener("input", applyFilter);
    form.addEventListener("change", applyFilter);
    applyFilter();
  });
})();

// Live-Suche und clientseitige Navigation für die serverseitig paginierte Patientenliste.
(() => {
  "use strict";
  const form = document.querySelector("[data-patient-search-form]");
  const list = document.querySelector("[data-patient-list]");
  const body = document.querySelector("[data-patient-rows]");
  const pages = document.querySelector("[data-patient-pages]");
  if (!form || !list || !body || !pages) return;

  const input = form.querySelector("[data-patient-search]");
  const empty = document.querySelector("[data-patient-empty]");
  const label = pages.querySelector("[data-patient-page-label]");
  const prev = pages.querySelector("[data-patient-prev]");
  const next = pages.querySelector("[data-patient-next]");
  const archived = new URLSearchParams(window.location.search).get("archiv") === "1";
  let timer = 0;
  let controller = null;

  const pageHref = (q, page) => {
    const p = new URLSearchParams();
    if (q) p.set("q", q);
    if (archived) p.set("archiv", "1");
    if (page > 1) p.set("page", String(page));
    const query = p.toString();
    return "/patienten" + (query ? "?" + query : "");
  };

  const patientRow = (p) => {
    const tr = document.createElement("tr");
    tr.dataset.patientRow = "";
    const nameCell = document.createElement("td");
    const link = document.createElement("a");
    link.href = "/patient/" + encodeURIComponent(p.id);
    const strong = document.createElement("strong");
    strong.textContent = p.name;
    link.appendChild(strong);
    nameCell.appendChild(link);
    tr.append(nameCell);
    for (const value of [p.dob, p.befunde, p.sessions, p.lastDate]) {
      const td = document.createElement("td");
      td.textContent = String(value == null ? "" : value);
      tr.appendChild(td);
    }
    return tr;
  };

  const setPageLink = (a, q, page, enabled) => {
    a.href = pageHref(q, page);
    a.setAttribute("aria-disabled", String(!enabled));
    a.classList.toggle("disabled", !enabled);
  };

  const load = async (page, historyMode) => {
    const q = input.value.trim();
    if (controller) controller.abort();
    const requestController = new AbortController();
    controller = requestController;
    list.setAttribute("aria-busy", "true");
    const query = new URLSearchParams({ page: String(page) });
    if (q) query.set("q", q);
    if (archived) query.set("archiv", "1");
    try {
      const response = await fetch("/api/patienten?" + query.toString(), {
        credentials: "same-origin", headers: { Accept: "application/json" }, signal: requestController.signal,
      });
      if (!response.ok) throw new Error("HTTP " + response.status);
      const data = await response.json();
      body.replaceChildren(...data.patients.map(patientRow));
      pages.dataset.page = String(data.page);
      pages.dataset.pages = String(data.pages);
      pages.dataset.total = String(data.total);
      label.textContent = data.total
        ? "Seite " + data.page + " von " + data.pages + " · " + data.total + " Patienten"
        : "Keine Patienten gefunden";
      setPageLink(prev, q, Math.max(1, data.page - 1), data.page > 1);
      setPageLink(next, q, Math.min(data.pages, data.page + 1), data.page < data.pages);
      empty.hidden = data.total > 0;
      if (historyMode === "push") history.pushState({}, "", pageHref(q, data.page));
      else if (historyMode === "replace") history.replaceState({}, "", pageHref(q, data.page));
    } catch (error) {
      if (error.name !== "AbortError") {
        label.textContent = "Patientenliste konnte nicht geladen werden. Bitte erneut versuchen.";
      }
    } finally {
      if (controller === requestController) list.setAttribute("aria-busy", "false");
    }
  };

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    clearTimeout(timer);
    load(1, "push");
  });
  input.addEventListener("input", () => {
    clearTimeout(timer);
    timer = window.setTimeout(() => load(1, "replace"), 180);
  });
  for (const [link, direction] of [[prev, -1], [next, 1]]) {
    link.addEventListener("click", (event) => {
      if (link.getAttribute("aria-disabled") === "true") {
        event.preventDefault();
        return;
      }
      event.preventDefault();
      load(Math.max(1, Number(pages.dataset.page || 1) + direction), "push");
    });
  }
  window.addEventListener("popstate", () => {
    const params = new URLSearchParams(window.location.search);
    input.value = params.get("q") || "";
    load(Number(params.get("page") || 1), "none");
  });
})();
