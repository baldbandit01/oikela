"""Offline product rehearsal. No network, real accounts or installer actions."""

import json
from pathlib import Path
from tempfile import TemporaryDirectory


def choose(question, options):
    print(question)
    for index, option in enumerate(options, 1):
        print(f"  {index}. {option}")
    while True:
        answer = input("Choose a number > ").strip()
        if answer in map(str, range(1, len(options) + 1)):
            return options[int(answer) - 1]
        print("Please choose one of the listed numbers.")


def start(record):
    private = "On the server or a private connection"
    internet = "Over the internet using my domain"
    route = choose("How will you open setup?", [private, internet])
    if route == internet:
        print("Anyone could reach the setup page. Only a verified owner can continue.")
        if input("Type OPEN to try temporary internet setup > ").strip() != "OPEN":
            print("Setup stayed private.")
            route = private
    record.write_text(json.dumps({"route": route, "step": "Choose household access"}))
    print(f"Setup saved on the simulated server. {route}.")


def resume(record):
    state = json.loads(record.read_text())
    state["route"] = "Closed"
    record.write_text(json.dumps(state))
    print("The first computer is gone. Any temporary setup access has expired.")
    print("On a second device, return through your server provider.")
    if choose("Simulate proof of ownership", ["Verified", "Unable to verify"]) != "Verified":
        print("Access denied. Progress saved. Try again through your provider.")
        return False
    state = json.loads(record.read_text())
    print(f"Resuming — {state['step']}")
    state["home"] = choose("How will your household get home?", [
        "On the home network only",
        "At home and away on approved devices",
        "From anywhere on the web with sign-in",
    ])
    state.update(step="Complete", route="Closed")
    record.write_text(json.dumps(state))
    print(f"Setup closed. Household access — {state['home']}.")
    print("Manage Home stays private in this rehearsal.")
    return True


if __name__ == "__main__":
    print("Practice only. Nothing will go online. Progress lasts for this exercise.")
    with TemporaryDirectory() as directory:
        server = Path(directory) / "progress.json"
        start(server)
        while not resume(server):
            if input("Try again? [y/N] ").strip().lower() != "y":
                break
