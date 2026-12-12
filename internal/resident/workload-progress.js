const progress = document.querySelector("[data-workload-progress]");
if (progress && typeof EventSource !== "undefined") {
  const events = new EventSource("/proxmox/events");
  const updates = progress.querySelector("[data-connection]");
  const environment = progress.hasAttribute("data-environment-progress");
  const environmentPhases = {
    "checking-provider": "Checking your connection",
    "verifying-image": "Verifying the system image",
    "uploading": "Preparing the verified image",
    "waiting-upload": "Preparing the verified image",
    "activating-managed-network": "Starting the dedicated network trial",
    "creating": "Creating the verification environment",
    "waiting-create": "Creating the verification environment",
    "starting": "Starting the environment",
    "capturing-host-key": "Checking trusted access",
    "verifying-guest": "Verifying secure connectivity"
  };
  events.onopen = () => { updates.textContent = "Progress updates automatically."; };
  events.onerror = () => { updates.textContent = "Reconnecting to live progress…"; };
  events.onmessage = ({ data }) => {
    const job = JSON.parse(data);
    progress.querySelector("[data-status]").textContent = environment ? "In progress" : job.Status;
    progress.querySelector("[data-phase]").textContent = environment
      ? (environmentPhases[job.Phase] || "Preparing your environment")
      : (job.Phase || "Starting").replaceAll("-", " ");
    if (job.Status !== "running") {
      events.close();
      window.location.reload();
    }
  };
}
