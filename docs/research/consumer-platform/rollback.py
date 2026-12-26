# SPDX-License-Identifier: AGPL-3.0-only
"""Counterexamples for proposed recovery rules. Abstract state, no provider calls."""
from itertools import product

# Each item is one independently visible effect in this model.
plans = {
    "prepared": ("guest",),
    "bridge": ("network", "policy", "guest"),
    "sdn": ("zone", "vnet", "subnet", "apply", "guest"),
}


def recover(state, journal, reboot, expired, proof, controller, local):
    if not local and not controller:
        return "stranded"
    if not reboot and not expired and proof == journal["id"]:
        return "confirmed"
    if not (expired or reboot):
        return "waiting"
    for key in reversed(journal["plan"]):
        if key not in state:
            continue
        if state[key] != journal["id"]:
            return "review"
        del state[key]
    return "reverted"


def run():
    for name, plan in plans.items():
        checks = 0
        for cut, reboot, controller in product(range(len(plan)+1), (False, True), (False, True)):
            # Timeout or earlier reboot, including lost ack before recording progress.
            journal = {"id": "op1", "plan": plan}
            baseline = {"existing": "owner"}
            state = baseline | dict.fromkeys(plan[:cut], "op1")
            if cut and not controller:
                assert recover(state.copy(), journal, reboot, not reboot, None, controller, False) == "stranded"
            if cut:
                changed = state | {plan[cut-1]: "owner"}
                assert recover(changed, journal, reboot, not reboot, None, controller, True) == "review"
                assert changed[plan[cut-1]] == "owner"
            assert recover(state, journal, reboot, not reboot, "old", controller, True) == "reverted"
            assert state == baseline
            assert recover(state, journal, True, True, None, controller, True) == "reverted"
            checks += 1
        full = dict.fromkeys(plan, "op1")
        assert recover(full, journal, False, False, "old", True, True) == "waiting"
        assert recover(full, journal, False, False, "op1", True, True) == "confirmed"
        print(name, checks, "timeout/reboot states passed")


if __name__ == "__main__":
    run()
