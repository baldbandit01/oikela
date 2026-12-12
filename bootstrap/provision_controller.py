"""Review or create one stopped oikela controller VM on Proxmox."""

import argparse
import hashlib
import ipaddress
import json
from pathlib import Path
import re
import shutil
import socket
import subprocess
import tempfile

from bootstrap.plan import CONTROLLER_NAME, digest, read_json, require
from bootstrap.preflight import evaluate


def review(inventory, revision, snapshot, public_key):
    require(isinstance(inventory, dict) and inventory.get("profile") == "proxmox-controller",
            "this bootstrap accepts only the Proxmox controller profile")
    report = evaluate(inventory, revision, snapshot)
    require(report["status"] == "pass", "; ".join(report["findings"]))
    require(len(public_key.splitlines()) == 1
            and re.match(r"^(ssh-|ecdsa-|sk-)[^ ]+ [A-Za-z0-9+/]+={0,2}(?: |$)", public_key),
            "supply exactly one OpenSSH public key")
    key = subprocess.run(
        ["ssh-keygen", "-l", "-f", "/dev/stdin"], input=public_key, text=True,
        capture_output=True, check=False,
    )
    require(key.returncode == 0, "invalid OpenSSH public key")
    guest = inventory["guests"]["controller"]
    vmid = str(guest["id"])
    storage = inventory["guest_storage"]
    prefix = ipaddress.IPv4Network(inventory["guest_network"]).prefixlen
    commands = [
        ["qm", "create", vmid, "--name", CONTROLLER_NAME, "--ostype", "l26",
         "--onboot", "0", "--scsihw", "virtio-scsi-pci", "--serial0", "socket", "--vga", "serial0"],
        ["qm", "set", vmid, "--scsi0", f"{storage}:0,import-from=<verified-image>"],
        ["qm", "set", vmid, "--ide2", f"{storage}:cloudinit", "--boot", "order=scsi0",
         "--citype", "nocloud"],
        ["qm", "set", vmid, "--cores", str(guest["cores"]), "--memory", str(guest["memory_mib"]),
         "--balloon", "0", "--onboot", "0", "--ciuser", inventory["operator"],
         "--sshkeys", "<reviewed-public-key>", "--ciupgrade", "0",
         "--net0", f"virtio,bridge={inventory['existing_guest_network']},firewall=1",
         "--ipconfig0", f"ip={guest['ip']}/{prefix},gw={inventory['guest_gateway']}"],
    ]
    reviewed = {
        "revision": revision,
        "plan_sha256": report["plan_sha256"],
        "snapshot_sha256": report["snapshot_sha256"],
        "public_key_sha256": hashlib.sha256(public_key.encode()).hexdigest(),
        "node": inventory["node"],
        "seed_image_sha512": inventory["seed_image_sha512"],
        "resize_if_smaller": ["qm", "disk", "resize", vmid, "scsi0", f"{guest['disk_gib']}G"],
        "target_disk_gib": guest["disk_gib"],
        "commands": commands,
    }
    return {**reviewed, "approval_sha256": digest(reviewed)}


def stage_image(image_path, directory, reviewed, run):
    staged = directory / "seed.qcow2"
    with image_path.open("rb") as source, staged.open("xb") as destination:
        shutil.copyfileobj(source, destination)
    with staged.open("rb") as image:
        actual = hashlib.file_digest(image, "sha512").hexdigest()
    require(actual == reviewed["seed_image_sha512"], "seed image does not match the reviewed SHA-512")
    result = run(["qemu-img", "info", "-f", "qcow2", "--output=json", str(staged)],
                 check=True, capture_output=True, text=True)
    metadata = json.loads(result.stdout)
    size = metadata.get("virtual-size")
    require(metadata.get("format") == "qcow2" and "backing-filename" not in metadata
            and not metadata.get("format-specific", {}).get("data", {}).get("data-file")
            and type(size) is int and 0 < size <= reviewed["target_disk_gib"] * 1024**3,
            "seed image must be a standalone QCOW2 that fits the reviewed disk")
    return staged, size


def apply(reviewed, inventory, public_key, image_path, approval,
          run=subprocess.run, hostname=socket.gethostname):
    require(approval == reviewed["approval_sha256"], "approval digest does not match current inputs")
    require(hostname().split(".")[0] == reviewed["node"], "run apply only on the reviewed Proxmox node")
    vmid = str(inventory["guests"]["controller"]["id"])
    with tempfile.TemporaryDirectory(prefix=f"{CONTROLLER_NAME}-") as work:
        directory = Path(work)
        image, size = stage_image(image_path, directory, reviewed, run)
        key = directory / "owner.pub"
        key.write_text(public_key, encoding="utf-8")
        run(["pvesh", "get", "/cluster/nextid", "--vmid", vmid], check=True)
        for command in reviewed["commands"]:
            argv = [
                arg.replace("<reviewed-public-key>", key.as_posix()).replace("<verified-image>", image.as_posix())
                for arg in command
            ]
            run(argv, check=True)
        if size < reviewed["target_disk_gib"] * 1024**3:
            run(reviewed["resize_if_smaller"], check=True)
    status = run(["qm", "status", vmid], check=True, capture_output=True, text=True)
    require(status.stdout.strip() == "status: stopped", "controller is not in the expected stopped state")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("inventory", type=Path)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--snapshot", type=Path, required=True)
    parser.add_argument("--public-key", type=Path, required=True)
    parser.add_argument("--approve", help="Apply locally on Proxmox using the reviewed approval SHA-256")
    parser.add_argument("--image", type=Path, help="Verified local Debian QCOW2 for an approved apply")
    args = parser.parse_args()
    if args.approve is not None and args.image is None:
        parser.error("--approve requires --image")
    try:
        inventory = read_json(args.inventory)
        public_key = args.public_key.read_text(encoding="utf-8")
        reviewed = review(inventory, args.revision, read_json(args.snapshot), public_key)
        if args.approve is None:
            print(json.dumps(reviewed, indent=2, sort_keys=True))
        else:
            apply(reviewed, inventory, public_key, args.image, args.approve)
            print("Controller VM created and stopped. Review Cloud-Init before first boot.")
    except subprocess.CalledProcessError as error:
        parser.error(f"{error.cmd[0]} returned {error.returncode}. Inspect the approved VM ID before retrying.")
    except (OSError, ValueError, TypeError) as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
