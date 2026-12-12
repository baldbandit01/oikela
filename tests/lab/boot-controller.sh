#!/usr/bin/env bash
# Boot a verified Debian seed without exposing a network or writing to the seed.
set -euo pipefail
umask 077
if (( $# != 2 )); then
    echo "usage: $0 SEED_QCOW2 TRUSTED_SHA512" >&2
    exit 2
fi
seed=$(realpath -- "$1")
[[ $2 =~ ^[a-f0-9]{128}$ ]]
read -r actual _ < <(sha512sum < "$seed")
[[ $actual == "$2" ]] || { echo 'Seed checksum mismatch' >&2; exit 1; }
work=$(mktemp -d "${TMPDIR:-/tmp}/oikela-boot-lab.XXXXXXXX")
worker=
cleanup() {
    if [[ -n $worker ]]; then
        kill "$worker" 2>/dev/null || true
        wait "$worker" 2>/dev/null || true
    fi
    rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
show_failure() {
    if [[ -f $work/serial.log ]]; then tail -60 "$work/serial.log" >&2; fi
}
qemu-img create -q -f qcow2 -F qcow2 -b "$seed" "$work/root.qcow2"
cat > "$work/user-data" <<'CLOUD'
#cloud-config
hostname: oikela-lab
manage_etc_hosts: true
runcmd:
  - [sh, -ec, 'test "$(hostname -s)" = oikela-lab; echo OIKELA_LAB_CLOUD_INIT_DONE > /dev/ttyS0']
power_state:
  mode: poweroff
  timeout: 30
  condition: true
CLOUD
printf 'instance-id: oikela-boot-lab\nlocal-hostname: oikela-lab\n' > "$work/meta-data"
printf 'version: 2\nethernets: {}\n' > "$work/network-config"
cloud-localds --network-config="$work/network-config" "$work/seed.img" "$work/user-data" "$work/meta-data"
args=()
if [[ -n ${OIKELA_QEMU_FIRMWARE_DIR:-} ]]; then args+=(-L "$OIKELA_QEMU_FIRMWARE_DIR"); fi
if [[ -n ${OIKELA_QEMU_BIOS:-} ]]; then args+=(-bios "$OIKELA_QEMU_BIOS"); fi
if [[ -n ${OIKELA_QEMU_KERNEL:-} || -n ${OIKELA_QEMU_INITRD:-} ]]; then
    [[ -r ${OIKELA_QEMU_KERNEL:-} && -r ${OIKELA_QEMU_INITRD:-} ]]
    args+=(-kernel "$OIKELA_QEMU_KERNEL" -initrd "$OIKELA_QEMU_INITRD"
        -append 'root=/dev/vda1 ro console=ttyS0 systemd.mask=systemd-networkd-wait-online.service')
fi
timeout -k 10s 180s "${OIKELA_QEMU:-qemu-system-x86_64}" "${args[@]}" \
    -accel tcg,thread=single -cpu qemu64 -m 768 -smp 1 -nic none -vga none -display none -monitor none \
    -serial "file:$work/serial.log" -drive "if=virtio,format=qcow2,file=$work/root.qcow2" \
    -drive "media=cdrom,format=raw,file=$work/seed.img" &
worker=$!
wait "$worker" || { show_failure; exit 1; }
worker=
grep -Fxq OIKELA_LAB_CLOUD_INIT_DONE < <(tr -d '\r' < "$work/serial.log") || { show_failure; exit 1; }
printf 'PASS: Debian boot, NoCloud setup, guest hostname, clean poweroff, overlay cleanup\n'
