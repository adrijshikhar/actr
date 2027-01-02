(function () {
  try {
    var pref = localStorage.getItem('actr.theme');
    var valid = pref === 'light' || pref === 'dark' || pref === 'system' ? pref : 'system';
    var prefersDark = !window.matchMedia || window.matchMedia('(prefers-color-scheme: dark)').matches;
    var resolved = valid === 'system' ? (prefersDark ? 'dark' : 'light') : valid;
    var root = document.documentElement;
    root.dataset.theme = resolved;
    if (resolved === 'dark') {
      root.classList.add('dark');
    } else {
      root.classList.remove('dark');
    }
  } catch {
    document.documentElement.dataset.theme = 'dark';
    document.documentElement.classList.add('dark');
  }
})();
