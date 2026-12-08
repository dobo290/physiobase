// Filtert die Liste der Befundbögen im Auswahlmenü auf der Patientenseite.
document.addEventListener('input', function (event) {
  const input = event.target.closest('[data-form-search]');
  if (!input) return;
  const picker = input.closest('.form-picker');
  if (!picker) return;
  const query = input.value.trim().toLowerCase();
  picker.querySelectorAll('[data-form-name]').forEach(function (item) {
    item.hidden = query !== '' && !item.dataset.formName.toLowerCase().includes(query);
  });
});
