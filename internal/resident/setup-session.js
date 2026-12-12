(() => {
  const main = document.querySelector("main");
  if (!main || location.pathname === "/setup/recovery-check") return;
  let notice;
  async function check() {
    try {
      const response = await fetch("/auth/session-status", {cache: "no-store", credentials: "same-origin"});
      if (!response.ok && response.status !== 401) return;
      const status = await response.json();
      const minutes = Math.ceil(status.RemainingSeconds / 60);
      if (minutes > 5) {
        if (notice) notice.hidden = true;
        return;
      }
      if (!notice) {
        notice = document.createElement("p");
        notice.className = "dd-alert";
        notice.setAttribute("role", "status");
        const panel = main.querySelector(".dd-panel");
        if (panel) panel.prepend(notice);
        else main.prepend(notice);
      }
      notice.hidden = false;
      notice.textContent = minutes > 0
        ? "Your setup session will expire in about " + minutes + " minute" + (minutes === 1 ? "" : "s") + ". Save any changes before leaving this step."
        : "Your setup session has ended. Reconnect using your setup recovery information or household account. Running operations continue.";
    } catch {
      // A disconnected controller is not evidence that the session expired.
    }
  }
  check();
  setInterval(check, 30 * 1000);
})();
