(() => {
  "use strict";
  const root = document.documentElement;
  const toggle = document.getElementById("theme-toggle");
  const media = window.matchMedia("(prefers-color-scheme: dark)");
  const key = "numen-pool-directory-theme";
  let saved;
  try { saved = localStorage.getItem(key); } catch (_) { /* storage unavailable */ }
  if (saved === "light" || saved === "dark") root.dataset.theme = saved;
  function currentTheme() { return root.dataset.theme || (media.matches ? "dark" : "light"); }
  function updateThemeButton() {
    const dark = currentTheme() === "dark";
    toggle.firstElementChild.textContent = dark ? "☀" : "☾";
    toggle.setAttribute("aria-label", dark ? "Switch to light theme" : "Switch to dark theme");
  }
  updateThemeButton();
  toggle.hidden = false;
  toggle.addEventListener("click", () => {
    root.dataset.theme = currentTheme() === "dark" ? "light" : "dark";
    try { localStorage.setItem(key, root.dataset.theme); } catch (_) { /* privacy mode */ }
    updateThemeButton();
  });
  if (media.addEventListener) media.addEventListener("change", updateThemeButton);

  const search = document.getElementById("pool-search");
  const count = document.getElementById("pool-count");
  const empty = document.getElementById("empty-state");
  const rows = Array.from(document.querySelectorAll("#pool-cards .pool-card"));
  // Keep all entries visible if JS is disabled. Search only filters local HTML.
  document.getElementById("search-wrap").hidden = false;
  function filter() {
    const query = search.value.trim().toLowerCase();
    let visible = 0;
    for (const row of rows) {
      const account = row.querySelector(".account-link")?.title || "";
      row.hidden = !(row.textContent + " " + account).toLowerCase().includes(query);
      if (!row.hidden) visible++;
    }
    count.textContent = visible + (visible === 1 ? " pool" : " pools");
    empty.hidden = visible !== 0;
  }
  search.addEventListener("input", filter);
  search.addEventListener("search", filter);
  filter();
})();
