#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
export ANSIBLE_LOCAL_TEMP="$work/ansible-local"
export ANSIBLE_REMOTE_TEMP="$work/ansible-remote"

for operator in house-operator backup-operator; do
  ssh-keygen -q -t ed25519 -N '' -f "$work/$operator"
  cat > "$work/$operator.yml" <<YAML
homefold_guests:
  hosts:
    localhost:
      ansible_connection: local
      homefold_guest_operator: $operator
      homefold_guest_operator_public_keys:
        - $(cat "$work/$operator.pub")
YAML
  ansible-playbook -i "$work/$operator.yml" ansible/guest-baseline.yml --syntax-check
  ansible-playbook -i "$work/$operator.yml" ansible/guest-baseline.yml --tags validate
done

sed '/homefold_guest_operator:/d' "$work/house-operator.yml" > "$work/missing.yml"
if ansible-playbook -i "$work/missing.yml" ansible/guest-baseline.yml --tags validate > "$work/missing.log" 2>&1; then
  echo 'Expected missing operator input to fail' >&2
  exit 1
fi
grep -q 'Set a non-root operator name' "$work/missing.log"

sed 's/ssh-ed25519 .*/ssh-ed25519 AAAA/' "$work/house-operator.yml" > "$work/invalid.yml"
if ansible-playbook -i "$work/invalid.yml" ansible/guest-baseline.yml --tags validate > "$work/invalid.log" 2>&1; then
  echo 'Expected malformed public key to fail' >&2
  exit 1
fi
grep -q 'Parse enrolled public keys on the controller' "$work/invalid.log"
grep -q 'is not a public key file' "$work/invalid.log"
