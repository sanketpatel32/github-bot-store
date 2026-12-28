// Copyright (c) 2026 Sanket Patel. MIT license.

// Apply an explicit override before first paint. Default to the device theme.
function setTheme(value) {
  if (value === "dark" || value === "light") document.documentElement.dataset.theme = value;
  else delete document.documentElement.dataset.theme;
}
try { setTheme(localStorage.getItem("repo-triage-theme")); } catch {}
window.addEventListener("storage", event => {
  if (event.key === "repo-triage-theme") setTheme(event.newValue);
});
