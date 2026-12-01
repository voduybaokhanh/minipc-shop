// Classic script (not a module) so the saved theme applies before first paint.
try {
  var saved = JSON.parse(localStorage.getItem("mps.theme"));
  if (saved === "light" || saved === "dark")
    document.documentElement.dataset.theme = saved;
} catch (e) {
  /* storage unavailable: fall back to prefers-color-scheme */
}
