// Verordnungsabhängige Mehrfachauswahl abrechenbarer Maßnahmen.
(() => {
  document.querySelectorAll("[data-rx-select]").forEach((rx) => {
    const form = rx.closest("form");
    const picker = form?.querySelector("[data-measure-picker]");
    if (!picker) return;
    const sync = () => {
      picker.querySelectorAll(".measure-choice[data-prescription]").forEach((choice) => {
        const input = choice.querySelector("[data-measure-choice]");
        const hidden = choice.dataset.prescription !== rx.value;
        choice.hidden = hidden;
        input.disabled = hidden;
        if (hidden) input.checked = false;
      });
    };
    rx.addEventListener("change", sync);
    sync();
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
