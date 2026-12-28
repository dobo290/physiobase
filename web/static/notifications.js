// Markiert einen Hinweis beim Öffnen als gelesen und verwaltet Topbar-Menüs sauber.
document.addEventListener('click', function (event) {
  // Andere geöffnete Topbar-Menüs (Hinweise, Sprache) bei Außenklick schließen.
  const openMenus = document.querySelectorAll('.topbar details[open]');
  openMenus.forEach(function (menu) {
    if (!menu.contains(event.target)) menu.removeAttribute('open');
  });

  const link = event.target.closest('[data-notice]');
  if (!link) return;
  const id = link.dataset.notice;
  if (!id) return;
  fetch('/hinweise/' + encodeURIComponent(id) + '/gelesen', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'X-Requested-With': 'fetch' },
    keepalive: true
  }).catch(function () {});
  document.querySelectorAll('.notify-badge').forEach(function (badge) {
    const n = Number(badge.textContent) - 1;
    if (n > 0) badge.textContent = String(n);
    else badge.remove();
  });
  const item = link.closest('li');
  if (item) item.classList.remove('unread');
});

document.addEventListener('keydown', function (event) {
  if (event.key !== 'Escape') return;
  document.querySelectorAll('.topbar details[open]').forEach(function (menu) {
    menu.removeAttribute('open');
  });
});

document.addEventListener('toggle', function (event) {
  const target = event.target;
  if (!(target instanceof HTMLDetailsElement) || !target.open) return;
  if (!target.closest('.topbar')) return;
  document.querySelectorAll('.topbar details[open]').forEach(function (menu) {
    if (menu !== target) menu.removeAttribute('open');
  });
}, true);
