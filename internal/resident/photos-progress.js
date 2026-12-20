(() => {
  const form = document.querySelector("form[data-photos]");
  if (!form) return;
  const status = form.querySelector('[role="status"]');
  const password = form.querySelector('input[type="password"]');
  const toggle = form.querySelector("[data-reveal]");
  function hide() {
    if (!toggle) return;
    password.type = "password";
    toggle.textContent = "Show password";
  }
  if (toggle) {
    toggle.hidden = false;
    toggle.addEventListener("click", () => {
      if (password.type === "text") return hide();
      password.type = "text";
      toggle.textContent = "Hide password";
    });
  }
  form.addEventListener("submit", event => {
    if (form.hasAttribute("aria-busy")) {
      event.preventDefault();
      return;
    }
    hide();
    form.setAttribute("aria-busy", "true");
    status.textContent = form.dataset.photos;
  });
  window.addEventListener("pageshow", () => {
    hide();
    form.removeAttribute("aria-busy");
    status.textContent = "";
  });
})();
