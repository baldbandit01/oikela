for (const field of document.querySelectorAll("input[data-reveal-on-focus]")) {
  field.addEventListener("focus", () => { field.type = "text"; });
  field.addEventListener("blur", () => { field.type = "password"; });
}

const hideRevealed = [];
for (const toggle of document.querySelectorAll("button[data-password-toggle]")) {
  const field = document.getElementById(toggle.dataset.passwordToggle);
  const status = document.getElementById(`${toggle.dataset.passwordToggle}-visibility`);
  if (!field || field.type !== "password" || !status) continue;
  const label = toggle.dataset.passwordLabel || "password";
  const noun = toggle.dataset.passwordNoun === "token" ? "token" : "password";
  const statusNoun = noun === "token" ? "Token" : "Password";
  const render = showing => {
    field.type = showing ? "text" : "password";
    toggle.textContent = `${showing ? "Hide" : "Show"} ${noun}`;
    toggle.setAttribute("aria-label", `${showing ? "Hide" : "Show"} ${noun} for ${label}`);
    status.textContent = `${statusNoun} ${showing ? "visible" : "hidden"}.`;
  };
  const hide = () => render(false);
  hideRevealed.push(hide);
  hide();
  toggle.hidden = false;
  toggle.addEventListener("click", () => {
    render(field.type === "password");
  });
  if (field.form) {
    field.form.addEventListener("submit", hide);
    field.form.addEventListener("reset", hide);
  }
  window.addEventListener("pagehide", hide);
  window.addEventListener("pageshow", hide);
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) hide();
  });
}

for (const method of document.querySelectorAll('input[name="method"]')) {
  method.addEventListener("change", () => hideRevealed.forEach(hide => hide()));
}

const recovery = document.querySelector("#setup-recovery-password code");
if (recovery) {
  const copy = document.getElementById("copy-recovery");
  const download = document.getElementById("download-recovery");
  const status = document.getElementById("copy-status");
  copy.hidden = !navigator.clipboard;
  download.hidden = false;
  copy.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(recovery.textContent);
      status.textContent = "Password copied.";
    } catch {
      status.textContent = "Could not copy automatically. Select the password and copy it manually.";
    }
  });
  download.addEventListener("click", () => {
    const content = [
      "Oikela temporary setup recovery — sensitive information",
      "Setup recovery password: " + recovery.textContent,
      "Reconnect through the trusted installer connection using the exact address it displays.",
      "If the connection closes, restart the installer tunnel. Use this password at setup sign-in.",
      "This is not permanent independent household recovery. Store securely and delete when retired.",
    ].join("\n");
    const url = URL.createObjectURL(new Blob([content], {type: "text/plain"}));
    const link = document.createElement("a");
    link.href = url;
    link.download = "oikela-setup-recovery.txt";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  });
}
