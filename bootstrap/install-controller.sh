#!/usr/bin/env bash
# Verify staged/downloaded artifacts, then delegate controller bootstrap to Go.
set -euo pipefail
umask 077

usage() {
    cat <<'USAGE'
Usage: install-controller.sh
  (--binary FILE | --binary-url HTTPS_URL) --binary-sha256 HEX
  (--image FILE | --image-url HTTPS_URL) --image-sha512 HEX
  --revision GIT_REVISION --inventory FILE --snapshot FILE --public-key FILE
  [--approve PLAN_SHA256]

Without --approve, print the reviewed plan and do not write to Proxmox.
For offline use, pass --binary and --image; no downloader is invoked.
Obtain the expected checksums independently of the downloads.
USAGE
}

die() { printf 'install-controller: %s\n' "$*" >&2; exit 1; }

binary= binary_url= binary_hash= image= image_url= image_hash=
revision= inventory= snapshot= public_key= approve=
while (( $# )); do
    case "$1" in
        -h|--help) usage; exit 0 ;;
        --binary|--binary-url|--binary-sha256|--image|--image-url|--image-sha512|\
        --revision|--inventory|--snapshot|--public-key|--approve)
            (( $# >= 2 )) && [[ -n $2 && $2 != --* ]] || die "missing value for $1"
            case "$1" in
                --binary) binary=$2 ;;
                --binary-url) binary_url=$2 ;;
                --binary-sha256) binary_hash=$2 ;;
                --image) image=$2 ;;
                --image-url) image_url=$2 ;;
                --image-sha512) image_hash=$2 ;;
                --revision) revision=$2 ;;
                --inventory) inventory=$2 ;;
                --snapshot) snapshot=$2 ;;
                --public-key) public_key=$2 ;;
                --approve) approve=$2 ;;
            esac
            shift 2 ;;
        *) die "unknown option: $1" ;;
    esac
done

[[ ( -n $binary && -z $binary_url ) || ( -z $binary && -n $binary_url ) ]] ||
    die 'specify exactly one of --binary and --binary-url'
[[ ( -n $image && -z $image_url ) || ( -z $image && -n $image_url ) ]] ||
    die 'specify exactly one of --image and --image-url'
[[ $binary_hash =~ ^[0-9a-f]{64}$ ]] || die 'expected lowercase SHA-256 for the binary'
[[ $image_hash =~ ^[0-9a-f]{128}$ ]] || die 'expected lowercase SHA-512 for the image'
[[ $revision =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ ]] || die 'expected a full Git revision'
[[ -z $approve || $approve =~ ^[0-9a-f]{64}$ ]] || die 'invalid approval SHA-256'
for input in "$inventory" "$snapshot" "$public_key"; do
    [[ -f $input && -r $input ]] || die 'inventory, snapshot and public key must be readable files'
done

tmp=$(mktemp -d "${TMPDIR:-/tmp}/oikela-install.XXXXXXXX") || die 'cannot create staging directory'
trap 'rm -rf -- "$tmp"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

download() {
    local url=$1 destination=$2
    [[ $url == https://* && $url != *[@?#]* ]] || die 'downloads require HTTPS'
    command -v curl >/dev/null || die 'curl is required only for URL inputs'
    # Ignore local curl configuration and prohibit URL-embedded credentials.
    curl --disable --globoff --disallow-username-in-url --fail --silent --show-error \
        --location --max-redirs 3 --proto '=https' --proto-redir '=https' \
        --connect-timeout 15 --max-time 600 --output "$destination" --url "$url"
}

verify() {
    local algorithm=$1 expected=$2 path=$3 actual
    [[ -f $path && -r $path ]] || die "unreadable artifact: $path"
    actual=$("$algorithm" < "$path") || die "could not hash $path"
    [[ ${actual%% *} == "$expected" ]] || die "$algorithm mismatch: $path"
}

if [[ -n $binary ]]; then
    [[ -f $binary && -r $binary ]] || die 'binary must be a readable file'
    cp -- "$binary" "$tmp/oikela"
else
    download "$binary_url" "$tmp/oikela"
fi
verify sha256sum "$binary_hash" "$tmp/oikela"
chmod 700 "$tmp/oikela"

if [[ -n $image_url ]]; then
    image=$tmp/seed.qcow2
    download "$image_url" "$image"
fi
verify sha512sum "$image_hash" "$image"

# Pin the local inputs for both preview and apply. Go checks the approved
# plan again and verifies the staged QCOW2 before issuing host commands.
cp -- "$inventory" "$tmp/inventory.json"
cp -- "$snapshot" "$tmp/snapshot.json"
cp -- "$public_key" "$tmp/operator.pub"
args=(bootstrap --revision "$revision" --inventory "$tmp/inventory.json"
      --snapshot "$tmp/snapshot.json" --public-key "$tmp/operator.pub")
"$tmp/oikela" "${args[@]}" > "$tmp/plan.json"
grep -Fxq "  \"seed_image_sha512\": \"$image_hash\"," "$tmp/plan.json" ||
    die 'verified image SHA-512 does not match the inventory plan'
if [[ -z $approve ]]; then
    cat -- "$tmp/plan.json"
else
    grep -Fxq "  \"approval_sha256\": \"$approve\"" "$tmp/plan.json" ||
        die 'approval SHA-256 does not match the current plan'
    "$tmp/oikela" "${args[@]}" --approve "$approve" --image "$image"
fi
