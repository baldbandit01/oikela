"""Disposable child for the #104 process replay fixture; no live dispatch."""

import json
import os
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))

from engineering.demo import ready
from engineering.dispatch_model import FixtureCoordinator, Ineligible


def checkpoint(path, result):
    temporary = Path(path + ".tmp")
    temporary.write_text(json.dumps(result), encoding="utf-8")
    os.replace(temporary, path)


def main():
    mode, stage, database, effect_path, output = sys.argv[1:]
    coordinator = FixtureCoordinator(database)
    coordinator.paused = False
    approval = ready("A")
    try:
        try:
            claim = coordinator.claim(
                "fixture/repo", approval, approval["details"]["scope"],
                "Ready" if mode in {"start", "gate"} else "In Progress",
                measurement_ready=True,
            )
            if claim["created"] and stage == "effect":
                if mode == "gate":
                    checkpoint(output, claim)
                    sys.stdin.buffer.read(1)  # parent may withdraw before binding
                phase = coordinator.reconcile(claim["key"], "running", "fixture-execution")
                if phase == "in-progress":
                    with open(effect_path, "a", encoding="utf-8") as effect:
                        effect.write("synthetic effect\n")
                        effect.flush()
                        os.fsync(effect.fileno())
                result = {**claim, "phase": phase}
            else:
                result = claim
        except Ineligible as error:
            result = {"blocked": str(error)}
    finally:
        coordinator.close()
    checkpoint(output + ".final" if mode == "gate" else output, result)
    if mode == "start":
        # The parent terminates this disposable process after the checkpoint.
        sys.stdin.buffer.read()


if __name__ == "__main__":
    main()
