"""Disposable child for the #104 process replay fixture; no live dispatch."""

import json
import os
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))

from engineering.demo import ready
from engineering.dispatch_model import FixtureCoordinator, Ineligible


def main():
    mode, stage, database, effect_path, output = sys.argv[1:]
    coordinator = FixtureCoordinator(database)
    coordinator.paused = False
    approval = ready("A")
    try:
        try:
            claim = coordinator.claim(
                "fixture/repo", approval, approval["details"]["scope"],
                "Ready" if mode == "start" else "In Progress",
                measurement_ready=True,
            )
            if claim["created"] and stage == "effect":
                coordinator.reconcile(claim["key"], "running", "fixture-execution")
                with open(effect_path, "a", encoding="utf-8") as effect:
                    effect.write("synthetic effect\n")
                    effect.flush()
                    os.fsync(effect.fileno())
            result = claim
        except Ineligible as error:
            result = {"blocked": str(error)}
    finally:
        coordinator.close()
    temporary = Path(output + ".tmp")
    temporary.write_text(json.dumps(result), encoding="utf-8")
    os.replace(temporary, output)
    if mode == "start":
        # The parent terminates this disposable process after the checkpoint.
        sys.stdin.buffer.read()


if __name__ == "__main__":
    main()
