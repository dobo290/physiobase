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

  // Eintragsart aus data-kind: "block", "notiz" oder "termin".
  const kindOf = (el, fallback) => {
    const k = el && el.dataset ? el.dataset.kind : "";
    return k === "block" || k === "notiz" ? k : (fallback || "termin");
  };
  const kindWord = (k) => (k === "block" ? "Sperrzeit" : k === "notiz" ? "Notiz" : "Termin");

  // ---------- Löschen (Schnellknopf, Kontextmenü) ----------
  const deleteItem = (kind, id, tag, who) => {
    const whoText = who ? " für " + who : "";
    const msg = kind === "termin" ? "Diesen Termin wirklich löschen?" : kindWord(kind) + whoText + " wirklich löschen?";
    if (!confirm(msg)) return;
    const form = document.createElement("form");
    form.method = "post";
    const resource = kind === "block" ? "block" : kind === "notiz" ? "notiz" : "termin";
    form.action = "/" + resource + "/" + id + "/loeschen";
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
    deleteItem(kindOf(del), del.dataset.appt, del.dataset.tag, del.dataset.who);
  });

  // Menü für einen Eintrag öffnen: Rechtsklick am Rechner, Langdruck am Touchscreen.
  // Liefert true, wenn ein Menü geöffnet wurde.
  const menuForTarget = (target, x, y) => {
    if (!target || !target.closest) return false;
    // Wochenansicht: Karte
    const body = target.closest(".cal-card-body");
    if (body) {
      const card = body.closest(".cal-card");
      if (!card) return false;
      const del = card.querySelector(".cal-card-delete");
      const pat = card.querySelector(".cal-card-patient");
      const bef = card.querySelector(".cal-card-befund");
      const kind = kindOf(del);
      const items = [{
        label: kindWord(kind) + " bearbeiten",
        action: () => { window.location.href = body.getAttribute("href"); },
      }];
      if (pat) items.push({ label: "Patientenakte öffnen", action: () => window.open(pat.getAttribute("href"), "_blank", "noopener") });
      if (bef) items.push({ label: "Aktuellen Befund öffnen", action: () => window.open(bef.getAttribute("href"), "_blank", "noopener") });
      if (del) items.push({
        label: kindWord(kind) + " löschen …",
        action: () => deleteItem(kind, del.dataset.appt, del.dataset.tag, del.dataset.who),
      });
      openMenu(x, y, items);
      return true;
    }
    // Tagesplan: Termin, Sperrzeit oder Notiz im SVG
    const link = target.closest("a.cal-link");
    if (!link) return false;
    const kind = kindOf(link);
    const items = [{
      label: kindWord(kind) + " bearbeiten",
      action: () => { window.location.href = link.getAttribute("href"); },
    }];
    if (kind === "termin" && link.dataset.patient && link.dataset.patient !== "0") {
      items.push({
        label: "Patientenakte öffnen",
        action: () => window.open("/patient/" + link.dataset.patient + "#termine", "_blank", "noopener"),
      });
      if (link.dataset.befund && link.dataset.befund !== "0") {
        items.push({
          label: "Aktuellen Befund öffnen",
          action: () => window.open("/befund/" + link.dataset.befund, "_blank", "noopener"),
        });
      }
    }
    items.push({
      label: kindWord(kind) + " löschen …",
      action: () => deleteItem(kind, link.dataset.appt, link.dataset.tag, link.dataset.who),
    });
    openMenu(x, y, items);
    return true;
  };

  // Rechtsklick (Maus, Stift) – auch das native Menü von Safari/Chrome unterdrücken.
  document.addEventListener("contextmenu", (evt) => {
    if (menuForTarget(evt.target, evt.clientX, evt.clientY)) evt.preventDefault();
  });

  // Langdruck (Touch): gleiches Menü, weil es am Touchscreen keinen Rechtsklick gibt.
  // gridMenu wird weiter unten gesetzt, sobald der Tagesplan im DOM ist.
  let gridMenu = null;
  const LONG_PRESS_MS = 500;
  let pressTimer = 0;
  let pressPoint = null;
  let pressTarget = null;
  let suppressTap = false;

  const cancelPress = () => {
    if (pressTimer) { clearTimeout(pressTimer); pressTimer = 0; }
    pressPoint = null;
    pressTarget = null;
  };

  document.addEventListener("touchstart", (evt) => {
    if (evt.touches.length !== 1) { cancelPress(); return; }
    const touch = evt.touches[0];
    pressTarget = evt.target;
    pressPoint = { x: touch.clientX, y: touch.clientY };
    pressTimer = window.setTimeout(() => {
      pressTimer = 0;
      if (!pressPoint || !pressTarget || drag) return;
      const hit = menuForTarget(pressTarget, pressPoint.x, pressPoint.y) ||
        (gridMenu && pressTarget.closest(".cal-svg") && gridMenu(pressPoint.x, pressPoint.y));
      if (hit) {
        suppressTap = true; // der folgende Klick darf nicht navigieren
        if (navigator.vibrate) navigator.vibrate(10);
      }
    }, LONG_PRESS_MS);
  }, { passive: true });

  document.addEventListener("touchmove", (evt) => {
    if (!pressPoint) return;
    const touch = evt.touches[0];
    if (!touch) { cancelPress(); return; }
    if (Math.abs(touch.clientX - pressPoint.x) > 10 || Math.abs(touch.clientY - pressPoint.y) > 10) cancelPress();
  }, { passive: true });

  document.addEventListener("touchend", (evt) => {
    cancelPress();
    if (!suppressTap) return;
    // Den vom Browser nachgeschobenen Klick schlucken und die Markierung aufheben.
    evt.preventDefault();
    window.setTimeout(() => { suppressTap = false; }, 400);
  }, { passive: false });

  document.addEventListener("touchcancel", () => { cancelPress(); suppressTap = false; }, { passive: true });

  // Klick direkt nach dem Langdruck abfangen (Capture, damit nichts navigiert).
  document.addEventListener("click", (evt) => {
    if (!suppressTap) return;
    suppressTap = false;
    evt.preventDefault();
    evt.stopPropagation();
  }, true);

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

  // Eingeklappte Formulare (#neu, #blocken, #notiz) bei Bedarf automatisch öffnen.
  const openDrawer = (id) => {
    const el = document.getElementById(id);
    if (el && el.tagName === "DETAILS") el.open = true;
    return el;
  };
  const openFromHash = () => {
    const h = (window.location.hash || "").slice(1);
    if (h === "neu" || h === "blocken" || h === "notiz") openDrawer(h);
  };
  openFromHash();
  window.addEventListener("hashchange", openFromHash);

  // Filter & Datumsfeld sofort anwenden (ohne Extra-Klick auf „Anzeigen“).
  document.addEventListener("change", (evt) => {
    const el = evt.target;
    if (el && el.matches && el.matches("[data-cal-autosubmit]") && el.form) {
      el.form.submit();
    }
  });

  // Live-Uhrzeit in der Dashboard-Tagesplan-Leiste + Auto-Scroll zur Jetzt-Linie.
  const updateClocks = () => {
    const now = new Date();
    const hh = String(now.getHours()).padStart(2, "0");
    const mm = String(now.getMinutes()).padStart(2, "0");
    document.querySelectorAll("[data-now-clock]").forEach((el) => {
      el.textContent = hh + ":" + mm;
    });
  };
  updateClocks();
  if (document.querySelector("[data-now-clock]")) {
    setInterval(updateClocks, 30000);
  }
  document.querySelectorAll("[data-scroll-now]").forEach((wrap) => {
    const g = wrap.querySelector(".cal-now-group[data-now-y]");
    const svg = wrap.querySelector("svg");
    if (!g || !svg) return;
    const vb = (svg.getAttribute("viewBox") || "").split(/\s+/).map(Number);
    const totalH = vb[3] || 0;
    const nowY = Number(g.getAttribute("data-now-y")) || 0;
    if (totalH > 0 && svg.scrollHeight > 0) {
      const targetPx = (nowY / totalH) * svg.scrollHeight - wrap.clientHeight * 0.3;
      wrap.scrollTop = Math.max(0, targetPx);
    }
  });

  // Leere Fläche: Formular vorbereiten statt neu laden.
  const prefillAppointment = (date, time, therapist) => {
    openDrawer("neu");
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
    openDrawer("blocken");
    const form = document.querySelector("#blocken form");
    if (!form) return;
    const d = form.querySelector('input[name="date"]');
    const t = form.querySelector('input[name="time"]');
    if (d) d.value = date;
    if (t) t.value = time;
    const sel = form.querySelector('select[name="therapists"]');
    if (sel) {
      const known = Array.from(sel.options).some((o) => o.value === String(therapist));
      for (const o of sel.options) o.selected = known ? o.value === String(therapist) : true;
    }
    form.scrollIntoView({ behavior: "smooth", block: "center" });
  };

  // Menü auf leerer Fläche des Tagesplans (Rechtsklick und Langdruck).
  gridMenu = (clientX, clientY) => {
    const p = point({ clientX, clientY });
    if (p.x < gutter || p.y < header || p.y > vb.height - 12) return false;
    const mins = startMin + snap((p.y - header) / px);
    const col = Math.max(0, Math.min(cols.length - 1, Math.floor((p.x - gutter) / colW)));
    const time = hhmm(mins);
    const therapist = cols[col] || "0";
    // Bevorzugt der Schnell-Dialog (quick.js) – er funktioniert auf jeder Seite.
    // Ohne Dialog: das Formular unten vorbelegen und dorthin springen.
    const quick = (mode) => {
      if (window.quickOpen && window.quickOpen(mode, { date: day, time, therapist })) return;
      if (mode === "termin") prefillAppointment(day, time, therapist);
      else prefillBlock(day, time, therapist);
    };
    openMenu(clientX, clientY, [
      { label: time + " – Termin anlegen", action: () => quick("termin") },
      { label: time + " – Zeit blocken", action: () => quick("block") },
      { label: time + " – Notiz", action: () => quick("notiz") },
    ]);
    return true;
  };

  svg.addEventListener("contextmenu", (evt) => {
    if (menuForTarget(evt.target, evt.clientX, evt.clientY) || gridMenu(evt.clientX, evt.clientY)) {
      evt.preventDefault();
    }
  });

  // ---------- Ziehen ----------
  let drag = null;
  let suppressClick = false;

  svg.addEventListener("pointerdown", (evt) => {
    if (evt.button !== 0) return;
    // Ziehen hat Vorrang: den Langdruck-Timer dafür abbrechen.
    cancelPress();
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

    const kind = kindOf(d.link);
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
