// Runs in <head> before first paint so the page never flashes the wrong theme. The Content-Security-Policy
// forbids inline scripts, so this is a file. Keep it in step with resolveTheme in src/lib/theme.ts.
(function () {
  var saved = null;
  try {
    saved = localStorage.getItem("studio-theme");
  } catch (e) {}
  var light = saved === "light" || (saved !== "dark" && matchMedia("(prefers-color-scheme: light)").matches);
  document.documentElement.classList.toggle("dark", !light);
})();
