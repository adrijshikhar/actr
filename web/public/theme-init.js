(function () {
  var pref = 'graphite';
  var density = 'standard';
  try {
    var storedTheme = localStorage.getItem('actr-theme');
    if (
      storedTheme === 'graphite' ||
      storedTheme === 'midnight' ||
      storedTheme === 'porcelain' ||
      storedTheme === 'system'
    ) {
      pref = storedTheme;
    }
    var storedDensity = localStorage.getItem('actr-density');
    if (storedDensity === 'standard' || storedDensity === 'compact') {
      density = storedDensity;
    }
  } catch {
    // localStorage unavailable in restricted contexts
  }
  var resolved = pref;
  if (pref === 'system') {
    try {
      resolved =
        window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches
          ? 'graphite'
          : 'porcelain';
    } catch {
      resolved = 'graphite';
    }
  }
  var isDark = resolved === 'graphite' || resolved === 'midnight';
  var root = document.documentElement;
  root.setAttribute('data-theme', resolved);
  root.setAttribute('data-density', density);
  root.classList.toggle('dark', isDark);
  root.style.colorScheme = isDark ? 'dark' : 'light';
})();
