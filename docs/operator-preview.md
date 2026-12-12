# Local operator preview

Try fictional controller and household scenarios in a loopback browser
session. The preview uses synthetic evidence and makes no live Proxmox
calls. For actual installation and household capabilities, see
[implementation status](status.md).

## Run the synthetic preview

From the Oikela repository root on a Linux x86-64 development machine,
use the [contributor prerequisites](contributing.md#set-up-and-build).
Choose an unused IPv4 loopback port.

```sh
bash tests/cloud-development.sh setup
run_dir=$(mktemp -d)
bash tests/cloud-development.sh build "$run_dir/oikela"
"$run_dir/oikela" preview --port 18793
```

Open [the loopback address](http://127.0.0.1:18793/) on the machine running
the preview. Stop it with Ctrl+C. The preview has no production sign-in or
management API. Brand assets are loaded from `brand/dist` by default.

Use the **Fictional preview** link to choose five representative states:
connected, stale verification, unavailable connection, interrupted installation,
and incomplete setup. Stale and unavailable examples can exercise a simulated
fresh check and return to the original evidence. Interrupted installation guides
the operator to review the partial installation rather than recreating it.
Every example identifies missing domain, backup and Photos availability.

## Historical preview evidence

These checks apply to the experimental browser preview recorded on
2026-11-29. They do not qualify a live household.

- Functional Go tests verify the five states, rejection of wrong controller or
  future/stale evidence, absence of false protection, retry behavior, exact asset
  scope, read-only HTTP and loopback Host restrictions. Existing Proxmox tests,
  Go vet and the 53 Python installer/planner regressions passed.
- Chromium validation through the actual loopback server exercised scenario
  switching, stale/unavailable recovery and reset, prevention of interrupted
  retry, Photos/protection links, keyboard skip, responsive widths 320/390/768/1440,
  light/dark rendering, font loading, local resources and absence of page errors.
  The reproducible browser check is `internal/operatorpreview/qa.mjs` (Playwright
  Core with installed Chromium, or the environment module variables below).
- The 24-hour freshness threshold and fictional retry are reversible development
  assumptions. Real controller evidence should eventually carry persisted check
  timestamps, verified enrollment outcome and scoped errors. Missing or stale
  evidence does not establish a healthy connection. No permanent state store or
  public API has been selected.
- The interface separates controller readiness, household readiness and protection.
  Photos is a fictional scenario with explicit unavailable status.
  Existing brand assets are reused and local; CSS handles responsive and dark
  behavior. Physical devices, screen-reader testing, broader accessibility,
  live integrated installation and real service/recovery qualification remain open.

Browser check, from the repository root with Playwright Core installed and its
Chromium browser available:

```sh
node internal/operatorpreview/qa.mjs http://127.0.0.1:18793/ /tmp/oikela-operator-evidence
```

Set `OIKELA_PLAYWRIGHT_MODULE` and `OIKELA_CHROMIUM_MODULE` if your
development environment supplies those modules separately. Use an installed
Chromium with its required libraries and fonts. The fixed loopback port in
the example must match the running preview.
