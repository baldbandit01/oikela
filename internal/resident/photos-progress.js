(() => {
  const form = document.querySelector("form[data-photos]");
  if (!form) return;
  const status = form.querySelector('[role="status"]');
  const button = form.querySelector('button[name="action"]');
  const check = form.querySelector("[data-check-photos]");
  let timer;
  // Keep the live region outside any busy subtree. aria-disabled leaves
  // the submitter's action in the POST while the handler rejects repeats.
  form.addEventListener("submit", event => {
    if (button.hasAttribute("aria-disabled")) {
      event.preventDefault();
      return;
    }
    button.setAttribute("aria-disabled", "true");
    check.hidden = true;
    status.textContent = form.dataset.photos;
    // The request may already have succeeded. Never replay a password
    // or assume the job failed just because navigation has not finished.
    timer = setTimeout(() => {
      status.textContent = "Still waiting for a reply. Check Photos progress before trying again.";
      check.hidden = false;
    }, 15000);
  });
  window.addEventListener("pagehide", () => clearTimeout(timer));
  window.addEventListener("pageshow", event => {
    if (!event.persisted || !button.hasAttribute("aria-disabled")) return;
    button.removeAttribute("aria-disabled");
    status.textContent = "This page may be out of date. Check Photos progress before trying again.";
    check.hidden = false;
  });
})();
