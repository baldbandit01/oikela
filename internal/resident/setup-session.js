(() => {
  const main = document.querySelector("main");
  if (!main || ["/setup/recovery-check", "/setup/welcome"].includes(location.pathname)) return;

  const csrf = main.querySelector('input[type="hidden"][name="csrf"]');
  const notice = document.createElement("div");
  notice.className = "dd-alert dd-session";
  const message = document.createElement("p");
  message.id = "setup-session-message";
  message.tabIndex = -1;
  message.setAttribute("role", "status");
  message.setAttribute("aria-atomic", "true");
  const button = document.createElement("button");
  button.type = "button";
  button.className = "dd-button";
  button.textContent = "Keep working";
  const resume = document.createElement("a");
  resume.href = "/setup/resume";
  resume.textContent = "Sign in to resume setup";
  notice.hidden = button.hidden = resume.hidden = true;
  button.setAttribute("aria-describedby", message.id);
  resume.setAttribute("aria-describedby", message.id);
  notice.append(message, button, resume);
  main.prepend(notice);

  let sequence = 0;
  let extending = false;
  function show(text, canContinue, expired) {
    notice.hidden = false;
    resume.hidden = !expired;
    if (message.textContent !== text) message.textContent = text;
    // Move focus before hiding the focused control. Replies must not steal
    // focus from someone who has already returned to the form.
    if (!canContinue && document.activeElement === button) {
      (expired ? resume : message).focus();
    }
    button.hidden = !canContinue;
  }

  async function check(extend = false) {
    if (extending || !resume.hidden) return;
    const request = ++sequence;
    const options = {cache: "no-store", credentials: "same-origin", redirect: "error"};
    if (extend) {
      extending = true;
      button.setAttribute("aria-disabled", "true");
      options.method = "POST";
      options.body = new URLSearchParams({action: "continue", csrf: csrf.value});
    }
    // A missing reply cannot tell us whether the server accepted continuation.
    // Bound the response body as well as the request, then resume read-only checks.
    const controller = new AbortController();
    options.signal = controller.signal;
    let timer;
    const timeout = new Promise((_, reject) => {
      timer = setTimeout(() => {
        controller.abort();
        reject(new Error("session check timed out"));
      }, 15000);
    });
    try {
      const response = await Promise.race([fetch("/auth/session-status", options), timeout]);
      if (extend && response.status === 403) {
        show("This page is out of date. Resume setup to check your saved steps. Unsaved changes may need to be entered again.", false, true);
        return;
      }
      if (!response.ok && response.status !== 401) throw new Error();
      const status = await Promise.race([response.json(), timeout]);
      if (request !== sequence) return;
      const minutes = Math.ceil(status.RemainingSeconds / 60);
      if (!Number.isFinite(minutes)) throw new Error();
      if (response.status === 401 || minutes <= 0) {
        show("Your session ended. Saved steps and running tasks are safe. Unsaved changes may need to be entered again.", false, true);
      } else if (minutes > 5) {
        if (extend || document.activeElement === button || document.activeElement === message) {
          show("You’re still signed in. Your form is open and hasn’t been submitted.", false, false);
        } else {
          notice.hidden = button.hidden = true;
        }
      } else {
        const time = minutes === 1 ? "about a minute" : "about " + minutes + " minutes";
        const action = status.CanContinue && csrf;
        const advice = action ? "Keep working without submitting this form." :
          status.CanContinue ? "Save any changes before leaving this step." :
          "Save any changes now. You’ll need to sign in again.";
        show("Your session ends in " + time + ". " + advice, action, false);
      }
    } catch {
      if (request === sequence) {
        show("We couldn’t confirm your session. Check your connection and leave this form open. We’ll check again automatically.", Boolean(csrf && !button.hidden), false);
      }
    } finally {
      clearTimeout(timer);
      if (extend) {
        extending = false;
        button.setAttribute("aria-disabled", "false");
      }
    }
  }
  button.addEventListener("click", () => {
    if (!button.hidden && csrf) check(true);
  });
  window.addEventListener("pageshow", event => { if (event.persisted) check(); });
  check();
  setInterval(check, 30 * 1000);
})();
