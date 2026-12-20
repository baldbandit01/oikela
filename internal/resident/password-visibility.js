(() => {
  for (const button of document.querySelectorAll("button[data-reveal]")) {
    const field = document.getElementById(button.getAttribute("aria-controls"));
    if (!field || !field.form || field.form !== button.form || field.type !== "password") continue;
    const render = visible => {
      field.type = visible ? "text" : "password";
      const action = visible ? "Hide" : "Show";
      button.textContent = action;
      button.setAttribute("aria-label", action + " " + button.dataset.reveal);
      button.setAttribute("aria-pressed", String(visible));
    };
    const hide = () => render(false);
    hide();
    button.hidden = false;
    button.addEventListener("click", () => render(field.type === "password"));
    field.form.addEventListener("submit", hide);
    field.form.addEventListener("reset", hide);
    window.addEventListener("pagehide", hide);
    window.addEventListener("pageshow", hide);
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) hide();
    });
  }
})();
