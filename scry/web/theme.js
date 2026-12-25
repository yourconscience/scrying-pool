// The theme: as the system has it, or as picked with the button in the menu. Loaded
// before the styles, so a page doesn't flash in the other one.
(() => {
  const root = document.documentElement;
  try {
    const saved = localStorage.getItem("scry-theme");
    if (saved === "light" || saved === "dark") root.dataset.theme = saved;
  } catch (e) { /* no storage: the system's theme */ }
  const system = matchMedia("(prefers-color-scheme: dark)");
  const dark = () => (root.dataset.theme || (system.matches ? "dark" : "light")) === "dark";
  const SUN = '<circle cx="12" cy="12" r="4.5"/><path d="M12 2v2.5M12 19.5V22M2 12h2.5M19.5 12H22M4.9 4.9l1.8 1.8M17.3 17.3l1.8 1.8M19.1 4.9l-1.8 1.8M6.7 17.3l-1.8 1.8"/>';
  const MOON = '<path d="M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5Z"/>';
  addEventListener("DOMContentLoaded", () => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "theme";
    const show = () => { // the button shows the theme it switches to
      b.title = dark() ? "Light theme" : "Dark theme";
      b.setAttribute("aria-label", b.title);
      b.innerHTML = `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${dark() ? SUN : MOON}</svg>`;
    };
    b.addEventListener("click", () => {
      root.dataset.theme = dark() ? "light" : "dark";
      try { localStorage.setItem("scry-theme", root.dataset.theme); } catch (e) { /* for this page only */ }
      show();
      dispatchEvent(new Event("themechange"));
    });
    system.addEventListener("change", show);
    show();
    document.querySelector(".top").append(b);
  });
})();
