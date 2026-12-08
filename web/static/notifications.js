// Markiert einen Hinweis beim Öffnen als gelesen, ohne die Navigation zu blockieren.
document.addEventListener('click', function (event) {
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
  const badge = document.querySelector('.notify-badge');
  if (badge) {
    const n = Number(badge.textContent) - 1;
    if (n > 0) badge.textContent = String(n);
    else badge.remove();
  }
  const item = link.closest('li');
  if (item) item.classList.remove('unread');
});
