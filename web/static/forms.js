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
