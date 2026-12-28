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

// Interaktives Arbeitszeiten-Raster im Team-Bereich (Klick & Ziehen + Presets).
document.querySelectorAll('[data-work-grid]').forEach(function (form) {
  let dragging = false;
  let paintValue = true;

  const updateSummary = function () {
    const boxes = form.querySelectorAll('input[name="slot"]:checked');
    const sum = form.closest('article') && form.closest('article').querySelector('[data-work-sum]');
    if (!sum) return;
    if (boxes.length === 0) {
      sum.textContent = 'noch nicht eingeschränkt';
    } else {
      const hours = (boxes.length * 0.5).toFixed(1).replace('.', ',');
      sum.textContent = hours + ' Std./Woche';
    }
  };

  const setCell = function (cell, on) {
    const cb = cell.querySelector('input[name="slot"]');
    if (!cb) return;
    cb.checked = on;
    cell.classList.toggle('selected', on);
  };

  form.addEventListener('pointerdown', function (e) {
    const cell = e.target.closest('.work-cell');
    if (!cell || e.button !== 0) return;
    e.preventDefault();
    const cb = cell.querySelector('input[name="slot"]');
    paintValue = !(cb && cb.checked);
    dragging = true;
    setCell(cell, paintValue);
    updateSummary();
  });

  form.addEventListener('pointerover', function (e) {
    if (!dragging) return;
    const cell = e.target.closest('.work-cell');
    if (!cell) return;
    setCell(cell, paintValue);
    updateSummary();
  });

  form.addEventListener('click', function (e) {
    const cell = e.target.closest('.work-cell');
    if (cell) e.preventDefault();
  });

  document.addEventListener('pointerup', function () { dragging = false; });

  form.querySelectorAll('[data-work-preset]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      const mode = btn.dataset.workPreset;
      form.querySelectorAll('.work-cell').forEach(function (cell) {
        const wd = Number(cell.dataset.wd);
        const min = Number(cell.dataset.min);
        let on = false;
        if (mode === 'full') on = wd >= 1 && wd <= 5 && min >= 8 * 60 && min < 17 * 60;
        else if (mode === 'morning') on = wd >= 1 && wd <= 5 && min >= 8 * 60 && min < 12 * 60;
        setCell(cell, on);
      });
      updateSummary();
    });
  });
});

