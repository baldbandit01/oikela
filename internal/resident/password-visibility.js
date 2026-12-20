(() => {
  for (const button of document.querySelectorAll("button[data-reveal]")) {
    const field = document.getElementById(button.getAttribute("aria-controls"));
    if (!field || !field.form || field.form !== button.form || field.type !== "password") continue;
    // Keep text assistance off even when the password is briefly visible.
    field.spellcheck = false;
    field.autocapitalize = "off";
    field.autocorrect = false;
    const locked = () => button.getAttribute("aria-disabled") === "true";
    const render = visible => {
      field.type = visible ? "text" : "password";
      const action = locked() ? "Hidden" : visible ? "Hide" : "Show";
      button.textContent = action;
      button.setAttribute("aria-label", action + " " + button.dataset.reveal);
      button.setAttribute("aria-pressed", String(visible));
    };
    const hide = () => render(false);
    hide();
    button.hidden = false;
    // Reopening advanced connection details must require a fresh reveal.
    const details = field.closest?.("details");
    if (details) details.addEventListener("toggle", () => {
      if (!details.open) hide();
    });
    button.addEventListener("setup-expired", hide);
    button.addEventListener("click", () => {
      if (!locked()) render(field.type === "password");
    });
    // A blocked submit fires invalid on the field and skips submit.
    field.form.addEventListener("invalid", hide, true);
    field.form.addEventListener("submit", hide);
    field.form.addEventListener("reset", hide);
    window.addEventListener("pagehide", hide);
    window.addEventListener("pageshow", hide);
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) hide();
    });
  }
})();
