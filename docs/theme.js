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

// Shared by the checker and individual bot pages.
document.addEventListener("DOMContentLoaded", () => {
  const button = document.getElementById("theme");
  const system = matchMedia("(prefers-color-scheme: dark)");
  const isDark = () => (document.documentElement.dataset.theme || (system.matches ? "dark" : "light")) === "dark";
  function sync() {
    const dark = isDark();
    const symbol = dark
      ? '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/>'
      : '<path d="M20.5 14A9 9 0 0 1 10 3.5 8.9 8.9 0 1 0 20.5 14Z"/>';
    button.innerHTML = `<svg aria-hidden="true" class="icon" viewBox="0 0 24 24">${symbol}</svg>`;
    button.setAttribute("aria-label", dark ? "Use light mode" : "Use dark mode");
  }
  button.onclick = () => {
    const next = isDark() ? "light" : "dark";
    setTheme(next);
    try { localStorage.setItem("repo-triage-theme", next); } catch {}
    sync();
  };
  system.addEventListener("change", sync);
  window.addEventListener("storage", sync);
  sync();
});
