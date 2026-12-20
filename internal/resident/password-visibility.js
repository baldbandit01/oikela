(() => {
  for (const button of document.querySelectorAll("button[data-reveal]")) {
    const field = document.getElementById(button.getAttribute("aria-controls"));
    if (!field || !field.form || field.form !== button.form || field.type !== "password") continue;
    // Keep text assistance off even when the password is briefly visible.
    field.spellcheck = false;
    field.autocapitalize = "off";
    field.autocorrect = false;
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
