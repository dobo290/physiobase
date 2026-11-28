// Kalender: Ziehen (verschieben), Ziehen an der Unterkante (Dauer ändern),
// Kontextmenü (Rechtsklick) und schnelle Aktionen.
// Freiwillige Erleichterung – ohne JavaScript geht alles über die Formulare.
// Gespeichert wird über dieselben Server-Endpunkte wie die Formulare.
(() => {
  "use strict";

  // ---------- Kontextmenü ----------
  let menu = null;
  const closeMenu = () => { if (menu) { menu.remove(); menu = null; } };
  const openMenu = (x, y, items) => {
    closeMenu();
    menu = document.createElement("div");
    menu.className = "cal-menu";
    menu.setAttribute("role", "menu");
    for (const item of items) {
      const el = document.createElement("button");
      el.type = "button";
      el.textContent = item.label;
      el.setAttribute("role", "menuitem");
      el.addEventListener("click", () => { closeMenu(); item.action(); });
      menu.appendChild(el);
    }
    menu.style.left = x + "px";
    menu.style.top = y + "px";
    document.body.appendChild(menu);
    const r = menu.getBoundingClientRect();
    if (x + r.width > window.innerWidth - 8) menu.style.left = Math.max(8, window.innerWidth - r.width - 8) + "px";
    if (y + r.height > window.innerHeight - 8) menu.style.top = Math.max(8, window.innerHeight - r.height - 8) + "px";
  };
  document.addEventListener("click", (evt) => { if (menu && !menu.contains(evt.target)) closeMenu(); });
  document.addEventListener("keydown", (evt) => { if (evt.key === "Escape") closeMenu(); });
  window.addEventListener("scroll", closeMenu, true);

  // ---------- Löschen (Schnellknopf, Kontextmenü) ----------
  const deleteItem = (kind, id, tag, who) => {
    const whoText = who ? " für " + who : "";
    const msg = kind === "block" ? "Sperrzeit" + whoText + " wirklich löschen?" : "Diesen Termin wirklich löschen?";
    if (!confirm(msg)) return;
    const form = document.createElement("form");
    form.method = "post";
    form.action = "/" + (kind === "block" ? "block" : "termin") + "/" + id + "/loeschen";
    const add = (name, value) => {
      const input = document.createElement("input");
      input.type = "hidden";
      input.name = name;
      input.value = value;
      form.appendChild(input);
    };
    add("back", "kalender");
    add("tag", tag || "");
    document.body.appendChild(form);
    form.submit();
  };

  document.addEventListener("click", (evt) => {
    const del = evt.target.closest("a.cal-delete, a.cal-card-delete");
    if (!del) return;
    evt.preventDefault();
    deleteItem(del.dataset.kind === "block" ? "block" : "termin", del.dataset.appt, del.dataset.tag, del.dataset.who);
  });

  // Wochenansicht: Rechtsklick auf eine Karte.
  document.addEventListener("contextmenu", (evt) => {
    const body = evt.target.closest(".cal-card-body");
    if (!body) return;
    const card = body.closest(".cal-card");
    if (!card) return;
    const del = card.querySelector(".cal-card-delete");
    const pat = card.querySelector(".cal-card-patient");
    const isBlock = del && del.dataset.kind === "block";
    evt.preventDefault();
    const items = [{
      label: isBlock ? "Sperrzeit bearbeiten" : "Termin bearbeiten",
      action: () => { window.location.href = body.getAttribute("href"); },
    }];
    if (pat) items.push({ label: "Patientenakte öffnen", action: () => window.open(pat.getAttribute("href"), "_blank", "noopener") });
    if (del) items.push({
      label: isBlock ? "Sperrzeit löschen …" : "Termin löschen …",
      action: () => deleteItem(isBlock ? "block" : "termin", del.dataset.appt, del.dataset.tag, del.dataset.who),
    });
    openMenu(evt.clientX, evt.clientY, items);
  });

  // Datum oben ist selbst die Auswahl: nach dem Wählen direkt springen.
  document.querySelectorAll(".cal-jump input[type=date]").forEach((input) => {
    input.addEventListener("change", () => { if (input.form) input.form.requestSubmit(); });
  });

  const svg = document.querySelector(".cal-svg");
  if (!svg) return;

  const grid = parseInt(svg.dataset.calGrid, 10) || 10;
  const startMin = parseInt(svg.dataset.calStartmin, 10) || 480;
  const px = parseFloat(svg.dataset.calPxmin) || 1;
  const header = parseFloat(svg.dataset.calHeader) || 42;
  const gutter = parseFloat(svg.dataset.calGutter) || 62;
  const day = svg.dataset.calDay || "";
  const cols = (svg.dataset.calTherapists || "").split(",");
  const vb = svg.viewBox.baseVal;
  const colW = cols.length ? (vb.width - gutter - 4) / cols.length : vb.width;

  const hhmm = (mins) => String(Math.floor(mins / 60)).padStart(2, "0") + ":" + String(mins % 60).padStart(2, "0");
  const point = (evt) => {
    const p = svg.createSVGPoint();
    p.x = evt.clientX;
    p.y = evt.clientY;
    const m = svg.getScreenCTM();
    return m ? p.matrixTransform(m.inverse()) : p;
  };
  const snap = (value) => Math.round(value / grid) * grid;

  // Leere Fläche: Formular vorbereiten statt neu laden.
  const prefillAppointment = (date, time, therapist) => {
    const form = document.querySelector("#neu form");
    if (!form) return;
    const d = form.querySelector('input[name="t.appt.0.date"]');
    const t = form.querySelector('input[name="t.appt.0.time"]');
    const th = form.querySelector('select[name="t.appt.0.therapist"]');
    if (d) d.value = date;
    if (t) t.value = time;
    if (th) th.value = therapist;
    form.scrollIntoView({ behavior: "smooth", block: "center" });
    const p = form.querySelector('select[name="patient"]');
    if (p) setTimeout(() => p.focus(), 300);
  };
  const prefillBlock = (date, time, therapist) => {
    const form = document.querySelector("#blocken form");
    if (!form) return;
    const d = form.querySelector('input[name="date"]');
    const t = form.querySelector('input[name="time"]');
    if (d) d.value = date;
    if (t) t.value = time;
    const sel = form.querySelector('select[name="therapists"]');
    if (sel) for (const o of sel.options) o.selected = o.value === String(therapist);
    form.scrollIntoView({ behavior: "smooth", block: "center" });
  };

  svg.addEventListener("contextmenu", (evt) => {
    const link = evt.target.closest("a.cal-link");
    if (link) {
      evt.preventDefault();
      const kind = link.dataset.kind === "block" ? "block" : "termin";
      const items = [{
        label: kind === "block" ? "Sperrzeit bearbeiten" : "Termin bearbeiten",
        action: () => { window.location.href = link.getAttribute("href"); },
      }];
      if (kind === "termin" && link.dataset.patient && link.dataset.patient !== "0") {
        items.push({
          label: "Patientenakte öffnen",
          action: () => window.open("/patient/" + link.dataset.patient + "#termine", "_blank", "noopener"),
        });
      }
      items.push({
        label: kind === "block" ? "Sperrzeit löschen …" : "Termin löschen …",
        action: () => deleteItem(kind, link.dataset.appt, link.dataset.tag, link.dataset.who),
      });
      openMenu(evt.clientX, evt.clientY, items);
      return;
    }
    const p = point(evt);
    if (p.x < gutter || p.y < header || p.y > vb.height - 12) return;
    evt.preventDefault();
    const mins = startMin + snap((p.y - header) / px);
    const col = Math.max(0, Math.min(cols.length - 1, Math.floor((p.x - gutter) / colW)));
    const time = hhmm(mins);
    const therapist = cols[col] || "0";
    openMenu(evt.clientX, evt.clientY, [
      { label: time + " – Termin anlegen", action: () => prefillAppointment(day, time, therapist) },
      { label: time + " – Zeit blocken", action: () => prefillBlock(day, time, therapist) },
    ]);
  });

  // ---------- Ziehen ----------
  let drag = null;
  let suppressClick = false;

  svg.addEventListener("pointerdown", (evt) => {
    if (evt.button !== 0) return;
    const link = evt.target.closest("a.cal-link");
    if (!link) return;
    const rect = link.querySelector(".cal-block rect");
    if (!rect) return;
    const p = point(evt);
    const y = parseFloat(rect.getAttribute("y"));
    const h = parseFloat(rect.getAttribute("height"));
    const x = parseFloat(rect.getAttribute("x"));
    const w = parseFloat(rect.getAttribute("width"));
    const ghost = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    ghost.setAttribute("class", "cal-drag");
    ghost.setAttribute("x", x);
    ghost.setAttribute("y", y);
    ghost.setAttribute("width", w);
    ghost.setAttribute("height", h);
    ghost.setAttribute("rx", 4);
    svg.appendChild(ghost);
    drag = {
      link, rect, ghost, y, h, x, w,
      resize: p.y > y + h - 8,
      startY: p.y, startX: p.x,
      startMin: parseInt(link.dataset.startmin, 10) || startMin,
      duration: parseInt(link.dataset.duration, 10) || grid,
      col: parseInt(link.dataset.col, 10) || 0,
      newCol: null,
      moved: false,
    };
    svg.setPointerCapture(evt.pointerId);
    evt.preventDefault();
  });

  svg.addEventListener("pointermove", (evt) => {
    if (!drag) return;
    const p = point(evt);
    const dy = p.y - drag.startY;
    const dx = p.x - drag.startX;
    if (Math.abs(dy) + Math.abs(dx) > 3) drag.moved = true;
    if (drag.resize) {
      const nh = Math.max(grid, snap((drag.h + dy) / px)) * px;
      drag.ghost.setAttribute("height", Math.max(grid * px, nh));
      return;
    }
    const ny = drag.y + snap(dy / px) * px;
    const maxY = vb.height - drag.h - 12;
    const clamped = Math.max(header, Math.min(maxY, ny));
    drag.ghost.setAttribute("y", clamped);
    const col = Math.max(0, Math.min(cols.length - 1, Math.floor((p.x - gutter) / colW)));
    drag.newCol = col;
    drag.ghost.setAttribute("x", gutter + col * colW + 2);
    drag.ghost.setAttribute("width", colW - 4);
  });

  const finish = async (evt) => {
    if (!drag) return;
    const d = drag;
    drag = null;
    const ghostY = parseFloat(d.ghost.getAttribute("y"));
    const ghostH = parseFloat(d.ghost.getAttribute("height"));
    d.ghost.remove();
    if (svg.hasPointerCapture?.(evt.pointerId)) svg.releasePointerCapture(evt.pointerId);
    if (!d.moved) return; // Klick: Editor öffnen (normale Navigation)
    suppressClick = true;
    setTimeout(() => { suppressClick = false; }, 0);

    let newStart = d.startMin;
    let newDuration = d.duration;
    let newCol = d.col;
    if (d.resize) {
      newDuration = Math.max(grid, snap(ghostH / px));
    } else {
      newStart = startMin + snap((ghostY - header) / px);
      newCol = d.newCol === null ? d.col : d.newCol;
    }
    if (newStart === d.startMin && newDuration === d.duration && newCol === d.col) return;

    const body = new URLSearchParams();
    body.set("date", day);
    body.set("time", hhmm(newStart));
    body.set("duration", String(newDuration));
    body.set("therapist", cols[newCol] || "0");

    const kind = d.link.dataset.kind === "block" ? "block" : "termin";
    const url = "/" + kind + "/" + d.link.dataset.appt + "/verschieben";
    const post = (extra) => fetch(url, {
      method: "POST",
      // Ohne Content-Type schickt fetch text/plain – der Server parst dann kein Formular.
      headers: { Accept: "application/json", "Content-Type": "application/x-www-form-urlencoded" },
      body: extra ? body.toString() + "&" + extra : body.toString(),
    });

    try {
      let res = await post("");
      if (res.status === 409) {
        const data = await res.json().catch(() => null);
        const list = data && data.conflicts ? data.conflicts.join("\n") : "Überschneidung";
        if (!confirm("Dieser Termin überschneidet sich:\n\n" + list + "\n\nTrotzdem speichern?")) {
          window.location.reload();
          return;
        }
        res = await post("bestaetigt=1");
      }
      if (res.ok) {
        window.location.reload();
      } else {
        alert("Der Termin konnte nicht gespeichert werden.");
        window.location.reload();
      }
    } catch {
      alert("Der Termin konnte nicht gespeichert werden.");
      window.location.reload();
    }
  };

  svg.addEventListener("pointerup", finish);
  svg.addEventListener("pointercancel", finish);

  svg.addEventListener("click", (evt) => {
    if (!suppressClick) return;
    evt.preventDefault();
    evt.stopPropagation();
  }, true);
})();
