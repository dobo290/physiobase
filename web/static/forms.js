// Filtert die Liste der Befundbögen im Auswahlmenü auf der Patientenseite.
document.addEventListener('input', function (event) {
  const input = event.target.closest('[data-form-search]');
  if (input) {
    const picker = input.closest('.form-picker');
    if (!picker) return;
    const query = input.value.trim().toLowerCase();
    picker.querySelectorAll('[data-form-name]').forEach(function (item) {
      item.hidden = query !== '' && !item.dataset.formName.toLowerCase().includes(query);
    });
    return;
  }

  // Filtert große Patienten-Auswahllisten (z. B. bei „Neuer Termin“ und im Schnell-Dialog).
  const pInput = event.target.closest('[data-patient-search]');
  if (!pInput) return;
  const wrap = pInput.closest('[data-patient-picker]') || pInput.form;
  if (!wrap) return;
  const sel = wrap.querySelector('select[name="patient"]');
  if (!sel) return;

  // Ursprüngliche Optionen erst cachen, wenn sie geladen sind (wichtig für /api/quick).
  if (!sel._pbPatients && (sel.dataset.filled === '1' || sel.options.length > 1)) {
    sel._pbPatients = Array.from(sel.options).map(function (o) {
      return { value: o.value, text: o.textContent, lower: o.textContent.toLowerCase() };
    });
  }
  const all = sel._pbPatients;
  if (!all) return;

  const terms = pInput.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const prevValue = sel.value;
  const placeholder = all.filter(function (o) { return o.value === ''; });
  const matches = all.filter(function (o) {
    if (o.value === '') return false;
    return terms.every(function (t) { return o.lower.includes(t); });
  });

  sel.replaceChildren();
  placeholder.concat(matches).forEach(function (o) {
    const opt = document.createElement('option');
    opt.value = o.value;
    opt.textContent = o.text;
    sel.appendChild(opt);
  });

  if (terms.length > 0 && matches.length === 1) {
    sel.value = matches[0].value;
  } else if (matches.some(function (o) { return o.value === prevValue; })) {
    sel.value = prevValue;
  } else {
    sel.value = '';
  }

  const counter = wrap.querySelector('[data-patient-count]');
  if (counter) {
    const total = all.length - placeholder.length;
    if (!terms.length) {
      counter.textContent = '';
    } else if (matches.length === 0) {
      counter.textContent = '0 Treffer';
    } else {
      counter.textContent = matches.length + ' / ' + total;
    }
  }
});

// Interaktives Arbeitszeiten-Raster im Team-Bereich (Rechteck-Ziehen, Maus & Touch, Tagesklick + Presets).
document.querySelectorAll('[data-work-grid]').forEach(function (form) {
  const cells = Array.from(form.querySelectorAll('.work-cell'));
  let dragging = false;
  let paintValue = true;
  let startWd = 0;
  let startMin = 0;
  let baseState = null;

  const isSelected = function (cell) {
    const cb = cell.querySelector('input[name="slot"]');
    return !!(cb && cb.checked);
  };

  const setCell = function (cell, on) {
    const cb = cell.querySelector('input[name="slot"]');
    if (!cb) return;
    cb.checked = on;
    cell.classList.toggle('selected', on);
  };

  const isLunchBreak = function (min) {
    return min >= 12 * 60 && min < 12 * 60 + 40;
  };

  const updateSummary = function () {
    const boxes = form.querySelectorAll('input[name="slot"]:checked');
    const sum = form.closest('article') && form.closest('article').querySelector('[data-work-sum]');
    if (!sum) return;
    if (boxes.length === 0) {
      sum.textContent = 'noch nicht eingeschränkt';
    } else {
      let totalMin = 0;
      boxes.forEach(function (cb) {
        const parts = cb.value.split(':');
        if (parts.length === 3) totalMin += Number(parts[2]) - Number(parts[1]);
        else totalMin += 30;
      });
      const h = Math.floor(totalMin / 60);
      const m = String(totalMin % 60).padStart(2, '0');
      sum.textContent = h + ':' + m + ' Std./Woche';
    }
  };

  const applyRect = function (endWd, endMin) {
    const minWd = Math.min(startWd, endWd);
    const maxWd = Math.max(startWd, endWd);
    const minT = Math.min(startMin, endMin);
    const maxT = Math.max(startMin, endMin);
    cells.forEach(function (cell, idx) {
      const wd = Number(cell.dataset.wd);
      const min = Number(cell.dataset.min);
      const inRect = wd >= minWd && wd <= maxWd && min >= minT && min <= maxT;
      setCell(cell, inRect ? paintValue : baseState[idx]);
    });
    updateSummary();
  };

  const finishDrag = function () {
    if (!dragging) return;
    dragging = false;
    baseState = null;
    form.classList.remove('work-dragging');
  };

  form.addEventListener('pointerdown', function (e) {
    const cell = e.target.closest('.work-cell');
    if (!cell || (e.pointerType === 'mouse' && e.button !== 0)) return;
    e.preventDefault();
    dragging = true;
    startWd = Number(cell.dataset.wd);
    startMin = Number(cell.dataset.min);
    paintValue = !isSelected(cell);
    baseState = cells.map(isSelected);
    form.classList.add('work-dragging');
    applyRect(startWd, startMin);
  });

  document.addEventListener('pointermove', function (e) {
    if (!dragging) return;
    const hit = document.elementFromPoint(e.clientX, e.clientY);
    const cell = hit && hit.closest ? hit.closest('.work-cell') : null;
    if (!cell || !form.contains(cell)) return;
    applyRect(Number(cell.dataset.wd), Number(cell.dataset.min));
  });

  document.addEventListener('pointerup', finishDrag);
  document.addEventListener('pointercancel', finishDrag);

  form.addEventListener('click', function (e) {
    const cell = e.target.closest('.work-cell');
    if (cell && e.detail > 0) e.preventDefault();
  });

  // Tastatur-Umschalten per Leertaste auf der Checkbox synchron halten.
  form.addEventListener('change', function (e) {
    const cb = e.target.closest('input[name="slot"]');
    if (!cb) return;
    const cell = cb.closest('.work-cell');
    if (cell) cell.classList.toggle('selected', cb.checked);
    updateSummary();
  });

  // Klick auf einen Wochentag (Mo–So) schaltet den Tag um (08:00–17:00 / leer).
  form.querySelectorAll('[data-work-day]').forEach(function (btn, idx) {
    btn.addEventListener('click', function () {
      const wd = idx + 1;
      const dayCells = cells.filter(function (c) { return Number(c.dataset.wd) === wd; });
      const anyOn = dayCells.some(isSelected);
      dayCells.forEach(function (c) {
        const min = Number(c.dataset.min);
        setCell(c, anyOn ? false : (min >= 8 * 60 && min < 17 * 60 && !isLunchBreak(min)));
      });
      updateSummary();
    });
  });

  form.querySelectorAll('[data-work-preset]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      const mode = btn.dataset.workPreset;
      if (mode === 'copy-mon') {
        const mon = {};
        cells.forEach(function (c) {
          if (Number(c.dataset.wd) === 1) mon[c.dataset.min] = isSelected(c);
        });
        cells.forEach(function (c) {
          const wd = Number(c.dataset.wd);
          if (wd >= 2 && wd <= 5) setCell(c, !!mon[c.dataset.min]);
        });
        updateSummary();
        return;
      }
      cells.forEach(function (cell) {
        const wd = Number(cell.dataset.wd);
        const min = Number(cell.dataset.min);
        let on = false;
        if (mode === 'full') on = wd >= 1 && wd <= 5 && min >= 8 * 60 && min < 17 * 60 && !isLunchBreak(min);
        else if (mode === 'eight') on = wd >= 1 && wd <= 5 && min >= 8 * 60 && min < 16 * 60 && !isLunchBreak(min);
        else if (mode === 'morning') on = wd >= 1 && wd <= 5 && min >= 8 * 60 && min < 12 * 60;
        setCell(cell, on);
      });
      updateSummary();
    });
  });

  // Speichern ohne Neuladen / Scroll-Sprung (Fallback auf normales Formular bei Fehler).
  form.addEventListener('submit', function (e) {
    if (!window.fetch || !window.FormData) return;
    e.preventDefault();
    const btn = form.querySelector('button[type="submit"]');
    let status = form.querySelector('[data-work-status]');
    if (!status && btn) {
      status = document.createElement('span');
      status.className = 'ok small';
      status.dataset.workStatus = '1';
      status.setAttribute('role', 'status');
      status.style.marginLeft = '.75rem';
      btn.insertAdjacentElement('afterend', status);
    }
    if (btn) btn.disabled = true;
    const body = new URLSearchParams(new FormData(form));
    fetch(form.action, {
      method: 'POST',
      body: body,
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8' }
    })
      .then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.text();
      })
      .then(function (html) {
        const curUrlaub = document.querySelector('#urlaub');
        if (curUrlaub && window.DOMParser) {
          const doc = new DOMParser().parseFromString(html, 'text/html');
          const nextUrlaub = doc.querySelector('#urlaub');
          if (nextUrlaub) {
            const scrollY = window.scrollY;
            curUrlaub.replaceWith(nextUrlaub);
            window.scrollTo({ top: scrollY, behavior: 'instant' });
          }
        }
        if (status) {
          status.textContent = 'Gespeichert.';
          status.hidden = false;
          clearTimeout(status._hideTimer);
          status._hideTimer = setTimeout(function () { status.hidden = true; }, 3000);
        }
      })
      .catch(function () { form.submit(); })
      .finally(function () { if (btn) btn.disabled = false; });
  });
});

// Jahresauswahl im Team-Bereich ohne Neuladen / Scroll-Sprung umschalten.
document.addEventListener('click', function (e) {
  const link = e.target.closest('.year-picker a');
  if (!link || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
  if (!window.fetch || !window.DOMParser) return;
  const targetSel = document.querySelector('#urlaub') ? '#urlaub' : 'main article';
  const current = document.querySelector(targetSel);
  if (!current) return;
  e.preventDefault();
  const scrollY = window.scrollY;
  current.setAttribute('aria-busy', 'true');
  fetch(link.href, { credentials: 'same-origin', headers: { Accept: 'text/html' } })
    .then(function (r) {
      if (!r.ok) throw new Error('HTTP ' + r.status);
      return r.text();
    })
    .then(function (html) {
      const doc = new DOMParser().parseFromString(html, 'text/html');
      const next = doc.querySelector(targetSel);
      if (!next) { window.location.href = link.href; return; }
      current.replaceWith(next);
      // Auf der Team-Übersicht auch die Jahresauswahl im Seitenkopf aktualisieren.
      if (targetSel === 'main article') {
        const curHead = document.querySelector('.year-picker');
        const nextHead = doc.querySelector('.year-picker');
        if (curHead && nextHead) curHead.replaceWith(nextHead);
      }
      if (window.history && window.history.replaceState) {
        window.history.replaceState(null, '', link.href);
      }
      window.scrollTo({ top: scrollY, behavior: 'instant' });
    })
    .catch(function () { window.location.href = link.href; })
    .finally(function () {
      const el = document.querySelector(targetSel);
      if (el) el.removeAttribute('aria-busy');
    });
});

