(() => {
  const form = document.querySelector("form[data-photos]");
  if (!form) return;
  const status = form.querySelector('[role="status"]');
  const button = form.querySelector('button[name="action"]');
  // Keep the live region outside any busy subtree. aria-disabled leaves
  // the submitter's action in the POST while the handler rejects repeats.
  form.addEventListener("submit", event => {
    if (button.hasAttribute("aria-disabled")) {
      event.preventDefault();
      return;
    }
    button.setAttribute("aria-disabled", "true");
    status.textContent = form.dataset.photos;
  });
  window.addEventListener("pageshow", () => {
    button.removeAttribute("aria-disabled");
    status.textContent = "";
  });
})();
