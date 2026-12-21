// Sets the light or dark theme before the page is drawn, so it never
// flashes. "auto" follows the system, like Fanar's own Appearance setting.
(function () {
  var pref = 'auto';
  try { pref = localStorage.getItem('fanar-docs-theme') || 'auto'; } catch (e) { /* private window */ }
  var dark = pref === 'dark' || (pref === 'auto' && window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.setAttribute('data-theme', dark ? 'night' : 'day');
  document.documentElement.setAttribute('data-pref', pref);
})();
