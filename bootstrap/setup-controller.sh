#!/usr/bin/env bash
# Interactive first-install entry point. The verified package supplies the executor.
set -euo pipefail
umask 077
die() { printf 'setup-controller: %s\n' "$*" >&2; exit 1; }
ask() {
    local prompt=$1 default=${2-} answer
    if [[ -n $default ]]; then
        read -r -p "$prompt [$default]: " answer || die 'input ended'
        printf '%s' "${answer:-$default}"
    else
        read -r -p "$prompt: " answer || die 'input ended'
        printf '%s' "$answer"
    fi
}
choose() {
    local prompt=$1 default=$2 answer index option
    shift 2
    while true; do
        printf '%s\n' "$prompt" >&2
        index=1
        for option in "$@"; do
            printf '  %d) %s\n' "$index" "$option" >&2
            (( index += 1 ))
        done
        answer=$(ask 'Select an option' "$default") || return
        index=1
        for option in "$@"; do
            if [[ $answer == "$index" || $answer == "$option" ]]; then
                printf '%s' "$option"
                return
            fi
            (( index += 1 ))
        done
        printf 'Select one of the listed options.\n' >&2
        [[ -t 0 ]] || return 1
    done
}
ask_yes_no() {
    local answer
    while true; do
        answer=$(ask "$1 (y/n)" "$2") || return
        case "${answer,,}" in
            y|yes) printf yes; return ;;
            n|no) printf no; return ;;
        esac
        printf 'Enter y or n.\n' >&2
        [[ -t 0 ]] || return 1
    done
}
ensure_packages() {
    local command_name package purpose approved
    local -a packages=() commands=()
    local -A listed=()
    while (( $# )); do
        command_name=$1 package=$2 purpose=$3
        shift 3
        command -v "$command_name" >/dev/null && continue
        commands+=("$command_name")
        if [[ ! ${listed[$package]+present} ]]; then
            listed[$package]=yes
            packages+=("$package")
        fi
        printf '  %s (%s): %s\n' "$package" "$command_name" "$purpose" >&2
    done
    (( ${#packages[@]} )) || return 0
    command -v apt-get >/dev/null || die 'Install the listed prerequisites using the host package manager, then retry.'
    [[ $(id -u) == 0 ]] || die 'Run setup as root to approve installation of the listed prerequisites.'
    local -a options=(--no-install-recommends --no-upgrade --no-remove)
    printf 'APT preview for missing prerequisites and their dependencies:\n' >&2
    apt-get --simulate "${options[@]}" install "${packages[@]}" </dev/null >&2 ||
        die 'APT could not prepare the prerequisite installation.'
    printf 'This changes packages on the Proxmox host. Controller creation has a separate approval.\n' >&2
    approved=$(ask_yes_no 'Install these prerequisite packages now?' no)
    [[ $approved == yes ]] || die 'Prerequisite installation declined.'
    apt-get --assume-yes "${options[@]}" install "${packages[@]}" </dev/null >&2 ||
        die 'Prerequisite installation failed.'
    for command_name in "${commands[@]}"; do
        command -v "$command_name" >/dev/null || die "prerequisite command is still unavailable: $command_name"
    done
}
ask_network_value() {
    local prompt=$1 default=$2 validator=$3 answer
    while true; do
        answer=$(ask "$prompt" "$default") || return
        if [[ -z $answer ]]; then
            printf '%s is required. Enter the value from the approved network or allocation record.\n' "$prompt" >&2
        elif ("$validator" "$answer"); then
            printf '%s' "$answer"
            return
        fi
        [[ -t 0 ]] || return 1
    done
}
verify() {
    local actual
    actual=$("$1" < "$3") || die "cannot hash $3"
    [[ ${actual%% *} == "$2" ]] || die "checksum mismatch: $3"
}
fetch() {
    local source=$1 dest=$2 username=${3-}
    if [[ $source == https://* ]]; then
        ensure_packages curl curl 'Download and verify release and Debian image artifacts over HTTPS.'
        local -a auth=()
        [[ -z $username ]] || auth=(--user "$username")
        curl --disable --globoff --disallow-username-in-url --fail --silent --show-error \
            --location --max-redirs 3 --proto '=https' --proto-redir '=https' \
            --connect-timeout 15 --max-time 600 "${auth[@]}" --output "$dest" --url "$source"
    else
        [[ -f $source && -r $source ]] || die "expected a readable staged file or HTTPS URL: $source"
        cp -- "$source" "$dest"
    fi
}
label() { [[ $1 =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || die "invalid identifier: $1"; }
number() { [[ $1 =~ ^(0|[1-9][0-9]{0,8})$ ]] || die "invalid integer: $1"; }
address() { [[ $1 =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || die "invalid IPv4 address: $1"; }
network() { [[ $1 =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}/[0-9]{1,2}$ ]] || die "invalid IPv4 subnet: $1"; }
canonical_network() {
    local value=$1 bits ipv4 masked
    local -a octets
    [[ $value =~ ^([0-9]{1,3})\.([0-9]{1,3})\.([0-9]{1,3})\.([0-9]{1,3})/([0-9]{1,2})$ ]] || return 1
    octets=("${BASH_REMATCH[@]:1:4}")
    bits=$((10#${BASH_REMATCH[5]}))
    (( bits <= 32 && 10#${octets[0]} <= 255 && 10#${octets[1]} <= 255 && 10#${octets[2]} <= 255 && 10#${octets[3]} <= 255 )) || return 1
    ipv4=$(( (10#${octets[0]} << 24) | (10#${octets[1]} << 16) | (10#${octets[2]} << 8) | 10#${octets[3]} ))
    masked=$(( ipv4 & ((0xffffffff << (32-bits)) & 0xffffffff) ))
    printf '%d.%d.%d.%d/%d' "$((masked >> 24))" "$(((masked >> 16) & 255))" "$(((masked >> 8) & 255))" "$((masked & 255))" "$bits"
}
json_list() {
    local value first=1
    printf '['
    for value in "$@"; do
        (( first )) || printf ','
        first=0
        printf '"%s"' "$value"
    done
    printf ']'
}

# The package builder fills these in for the standalone launcher.
bundled_release_version=
bundled_archive_sha256=
custom_artifacts=no
case "${1-}" in
    '') ;;
    --custom-artifacts) custom_artifacts=yes; shift ;;
    --help|-h)
        printf 'Usage: bash setup-controller.sh [--custom-artifacts]\n'
        printf 'Use --custom-artifacts for staged files, custom URLs, or authenticated release discovery.\n'
        exit 0 ;;
esac
[[ $# == 0 ]] || die 'see --help for installer options'
printf 'oikela controller setup — review before creating and enrolling one controller.\n' >&2
ensure_packages mktemp coreutils 'Create a private workspace for artifacts.' \
    sha256sum coreutils 'Verify release archive and executable digests.' \
    sha512sum coreutils 'Verify the Debian base image digest.' \
    tar tar 'Unpack the verified release archive.' \
    gzip gzip 'Decompress release assets.' \
    sed sed 'Read version and digest fields from verified metadata.' \
    grep grep 'Check installer and Proxmox configuration evidence.' \
    cmp diffutils 'Compare provider topology against the reviewed snapshot.'
work=$(mktemp -d "${TMPDIR:-/tmp}/oikela-controller-setup.XXXXXXXX")
printf 'Private installation files: %s\n' "$work" >&2
registry=${OIKELA_RELEASE_REGISTRY:-}
publisher=${OIKELA_RELEASE_PUBLISHER:-}
release_registry() {
    [[ $registry =~ ^https://[a-zA-Z0-9.-]+(:[0-9]+)?/?$ &&
       $publisher =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]*$ ]] ||
        die 'Set OIKELA_RELEASE_REGISTRY and OIKELA_RELEASE_PUBLISHER for the approved Forgejo package registry.'
    registry=${registry%/}
}
username=
if [[ -n $bundled_release_version && $custom_artifacts == no ]]; then
    release_registry
    version=$bundled_release_version
    package="$registry/api/packages/$publisher/generic/oikela/$version/oikela-$version-linux-amd64.tar.gz"
    package_hash=$bundled_archive_sha256
    printf 'Selected release: %s\n' "$version" >&2
    seed_source=latest
else
    if [[ -n $registry && -n $publisher ]]; then
        package=$(ask 'Release archive (latest, staged path, or HTTPS URL)' latest)
    else
        package=$(ask 'Release archive (staged path or HTTPS URL)')
    fi
    if [[ $package == latest || $package == https://* ]]; then
        username=$(ask 'Git repo username (leave blank to pull the latest public version)')
        [[ -z $username || $username =~ ^[a-zA-Z0-9_.@-]+$ ]] || die 'enter only the Git repo username'
    fi
    if [[ $package == latest ]]; then
        release_registry
        ensure_packages jq jq 'Read release versions from the package registry.'
        # Forgejo paginates package versions. Prefer the highest stable semantic version.
        page=1
        : > "$work/packages.jsonl"
        while :; do
            fetch "$registry/api/v1/packages/$publisher?type=generic&q=oikela&limit=50&page=$page" "$work/packages-page.json" "$username"
            jq -e 'type == "array"' "$work/packages-page.json" >/dev/null || die 'invalid package listing'
            jq -c '.[] | select(.name == "oikela" and .type == "generic")' "$work/packages-page.json" >> "$work/packages.jsonl"
            [[ $(jq 'length' "$work/packages-page.json") == 50 ]] || break
            (( page += 1 ))
            (( page <= 100 )) || die 'package listing exceeds discovery limit'
        done
        version=$(jq -ers '
            map(.version | strings) as $versions
            | ($versions
                | map(select(test("^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$")))
                | sort_by(split(".") | map([length, .]))
                | last)
        ' "$work/packages.jsonl") || die 'no stable oikela release found; specify a staged or versioned archive'
        package="$registry/api/packages/$publisher/generic/oikela/$version/oikela-$version-linux-amd64.tar.gz"
        printf 'Selected release: %s\n' "$version" >&2
        package_hash=$(ask 'Independent trusted release archive SHA-256 for this version')
    else
        package_hash=$(ask 'Trusted release archive SHA-256')
    fi
    seed_source=$(ask 'Debian seed (latest, staged path, or HTTPS URL)' latest)
fi
[[ $package_hash =~ ^[0-9a-f]{64}$ ]] || die 'invalid archive SHA-256'
if [[ $seed_source == latest ]]; then
    ensure_packages awk mawk 'Read dated Debian image entries from publisher manifests.'
    debian=https://cdimage.debian.org/images/cloud/trixie
    fetch "$debian/latest/SHA512SUMS" "$work/debian-SHA512SUMS"
    # Use the dated filename, never the mutable latest alias for the image download.
    dated_entry() {
        awk '$2 ~ /^\*?debian-13-genericcloud-amd64-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]-[0-9]+\.qcow2$/ {sub(/^\*/, "", $2); print $1, $2}' "$1"
    }
    entry=$(dated_entry "$work/debian-SHA512SUMS")
    if [[ -z $entry ]]; then
        # Debian may publish only alias filenames under latest. Match that
        # publisher digest against recent immutable dated build manifests.
        alias_hash=$(awk '$2 ~ /^\*?debian-13-genericcloud-amd64\.qcow2$/ {print $1}' "$work/debian-SHA512SUMS")
        [[ $alias_hash =~ ^[0-9a-f]{128}$ ]] || die 'missing or ambiguous latest Debian checksum'
        fetch "$debian/" "$work/debian-builds.html"
        builds=$(grep -oE 'href="[0-9]{8}-[0-9]+/"' "$work/debian-builds.html" | cut -d'"' -f2 | tr -d / | sort -Vru | sed -n '1,10p')
        for build in $builds; do
            fetch "$debian/$build/SHA512SUMS" "$work/debian-dated-SHA512SUMS"
            entry=$(dated_entry "$work/debian-dated-SHA512SUMS" | awk -v hash="$alias_hash" '$1 == hash')
            [[ -z $entry ]] || break
        done
    fi
    [[ -n $entry && $entry != *$'\n'* ]] || die 'expected one dated Debian AMD64 genericcloud checksum'
    read -r seed_hash seed_name <<< "$entry"
    build=${seed_name#debian-13-genericcloud-amd64-}
    build=${build%.qcow2}
    seed_source="$debian/$build/$seed_name"
    printf 'Selected Debian image: %s\n' "$seed_name" >&2
else
    seed_hash=$(ask 'Trusted Debian seed SHA-512')
fi
[[ $seed_hash =~ ^[0-9a-f]{128}$ ]] || die 'invalid seed SHA-512'
printf 'release_source=%s\nrelease_sha256=%s\nseed_source=%s\nseed_sha512=%s\n' "$package" "$package_hash" "$seed_source" "$seed_hash" > "$work/artifacts.txt"
fetch "$package" "$work/release.tar.gz" "$username"
verify sha256sum "$package_hash" "$work/release.tar.gz"
mkdir "$work/release"
tar -xzf "$work/release.tar.gz" -C "$work/release"
(
    cd "$work/release"
    sha256sum -c SHA256SUMS
)
revision=$(sed -n 's/^binary_revision=//p' "$work/release/RELEASE")
binary_hash=$(sed -n 's/^binary_sha256=//p' "$work/release/RELEASE")
[[ $revision =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ && $binary_hash =~ ^[0-9a-f]{64}$ ]] || die 'invalid release metadata'
release_version=$(sed -n 's/^version=//p' "$work/release/RELEASE")
if [[ -n ${version-} ]]; then
    [[ $release_version == "$version" ]] || die 'release metadata does not match selected package version'
fi
printf 'release_version=%s\nrelease_revision=%s\n' "${release_version:-legacy}" "$revision" >> "$work/artifacts.txt"
binary="$work/release/oikela-linux-amd64"
verify sha256sum "$binary_hash" "$binary"
fetch "$seed_source" "$work/seed.qcow2"
verify sha512sum "$seed_hash" "$work/seed.qcow2"

node=$(hostname -s)
label "$node"
mode=$(choose 'Snapshot source' 1 live staged)
case "$mode" in
    live)
        command -v pvesh >/dev/null || die 'Live setup must run on an existing Proxmox node with pvesh.'
        ensure_packages jq jq 'Read Proxmox network and enrollment data.'
        ;;
    staged) ;;
    *) die 'choose live or staged' ;;
esac
suggested_id= suggested_bridge= suggested_subnet= suggested_gateway=
bridge_options=() vnets=()
# Local read-only precheck: the existing host operator can query cluster IDs
# and bridge configuration without adding any API permissions. Staged mode
# deliberately performs no host discovery, even if pvesh is installed.
if [[ $mode == live ]] && command -v pvesh >/dev/null && command -v jq >/dev/null; then
    if pvesh get /cluster/nextid --output-format json > "$work/nextid.json" 2>/dev/null; then
        suggested_id=$(jq -er 'tonumber | select(. >= 100 and . <= 999999999 and floor == .)' "$work/nextid.json" 2>/dev/null) || suggested_id=
    fi
    if pvesh get "/nodes/$node/network" --output-format json > "$work/host-networks.json" 2>/dev/null; then
        if jq -e 'type == "array"' "$work/host-networks.json" >/dev/null 2>&1; then
            jq '[.[] | select(.type == "bridge" and (.active == 1 or .active == true) and (.iface | type == "string")) | {iface,cidr,gateway}] | sort_by(.iface)' "$work/host-networks.json" > "$work/bridge-candidates.json"
            printf 'Active bridges (review which is approved for controller guests):\n' >&2
            jq -r '.[] | "  \(.iface)  \(.cidr // "no host IPv4 prefix")  \(.gateway // "no configured gateway")"' "$work/bridge-candidates.json" >&2
            mapfile -t bridge_options < <(jq -r '.[].iface' "$work/bridge-candidates.json")
            # Prefer a unique bridge without a host default gateway (often the
            # guest bridge). Never guess between several plausible bridges.
            suggested_bridge=$(jq -r 'if length == 1 then .[0].iface else [.[] | select((.gateway // "") == "")] | if length == 1 then .[0].iface else "" end end' "$work/bridge-candidates.json")
            [[ $suggested_bridge =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || suggested_bridge=
        fi
    fi
    if pvesh get /cluster/sdn/vnets --running 1 --output-format json > "$work/running-vnets.json" 2>/dev/null; then
        mapfile -t vnets < <(jq -r 'if type == "array" then [.[] | (.vnet // .id) | strings] | unique[] else empty end' "$work/running-vnets.json" 2>/dev/null)
        if (( ${#vnets[@]} )); then
            printf 'Running SDN VNets: %s\n' "${vnets[*]}" >&2
            # SDN networks may be the intended guest networks. Ask explicitly.
            suggested_bridge=
            for vnet in "${vnets[@]}"; do
                if [[ ! " ${bridge_options[*]} " == *" $vnet "* ]]; then
                    bridge_options+=("$vnet")
                fi
            done
        fi
    fi
elif [[ $mode == live ]]; then
    printf 'Network suggestions require pvesh and jq on the Proxmox host.\n' >&2
fi
name=$(ask 'Controller hostname' oikela-controller)
vmid=$(ask 'Unused controller VM ID' "$suggested_id")
for index in "${!bridge_options[@]}"; do
    printf '  %d) %s\n' "$((index + 1))" "${bridge_options[index]}" >&2
done
while true; do
    bridge=$(ask 'Existing Proxmox guest network (number or name)' "$suggested_bridge")
    if [[ $bridge =~ ^[1-9][0-9]{0,8}$ ]]; then
        if (( bridge <= ${#bridge_options[@]} )); then
            bridge=${bridge_options[bridge-1]}
            break
        fi
    elif ("label" "$bridge"); then
        break
    fi
    printf 'Select a listed network or enter the approved network name.\n' >&2
    [[ -t 0 ]] || exit 1
done
# Resolve subnet from the selected bridge, not the initially suggested one.
# The interface address is not necessarily the network address; mask it.
cidr=
if [[ -f $work/bridge-candidates.json ]]; then
    cidr=$(jq -r --arg bridge "$bridge" '.[] | select(.iface == $bridge) | .cidr // ""' "$work/bridge-candidates.json")
    suggested_gateway=$(jq -r --arg bridge "$bridge" '.[] | select(.iface == $bridge) | .gateway // ""' "$work/bridge-candidates.json")
fi
if [[ $mode == live && ( -z $cidr || -z $suggested_gateway ) ]] &&
    command -v pvesh >/dev/null && command -v jq >/dev/null &&
    pvesh get "/cluster/sdn/vnets/$bridge/subnets" --running 1 --output-format json > "$work/vnet-subnets.json" 2>/dev/null &&
    jq -e 'type == "array"' "$work/vnet-subnets.json" >/dev/null 2>&1; then
    jq '[.[] | select(.cidr | strings | test("^[0-9.]+/[0-9]+$")) | {cidr,gateway}]' \
        "$work/vnet-subnets.json" > "$work/vnet-ipv4-subnets.json"
    case $(jq length "$work/vnet-ipv4-subnets.json") in
        0) ;;
        1)
            cidr=$(jq -r '.[0].cidr' "$work/vnet-ipv4-subnets.json")
            suggested_gateway=$(jq -r '.[0].gateway // ""' "$work/vnet-ipv4-subnets.json")
            printf 'Running SDN configuration for %s supplied the network suggestion.\n' "$bridge" >&2 ;;
        *)
            cidr= suggested_gateway=
            printf 'Multiple IPv4 subnets are configured for %s. Choose the approved subnet and gateway:\n' "$bridge" >&2
            jq -r '.[] | "  \(.cidr)  \(.gateway // "no configured gateway")"' "$work/vnet-ipv4-subnets.json" >&2 ;;
    esac
fi
if [[ -n $cidr ]]; then
    suggested_subnet=$(canonical_network "$cidr") || suggested_subnet=
    [[ $suggested_gateway =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || suggested_gateway=
fi
if [[ $mode == live && -z $suggested_subnet ]]; then
    printf 'No single IPv4 subnet was discovered for %s. Check the running VNet or bridge settings.\n' "$bridge" >&2
fi
subnet=$(ask_network_value 'Controller subnet (CIDR)' "$suggested_subnet" network)
# A gateway is only a suggestion when the selected subnet is unchanged.
[[ $subnet == "$suggested_subnet" ]] || suggested_gateway=
gateway=$(ask_network_value 'Gateway IPv4 address' "$suggested_gateway" address)
ip=$(ask_network_value 'Controller IPv4 address' '' address)
storage=$(ask 'VM datastore' local-zfs)
cores=2 memory=2048 disk=16
custom=$(ask_yes_no 'Customize the standard size (2 cores, 2 GiB RAM, 16 GiB disk)?' no)
case "$custom" in
    yes)
        cores=$(ask 'CPU cores' "$cores")
        memory=$(ask 'Memory MiB' "$memory")
        disk=$(ask 'Root disk GiB' "$disk")
        ;;
    no) ;;
    *) die 'choose yes or no' ;;
esac
ensure_packages ssh-keygen openssh-client 'Validate and fingerprint the operator public key.'
operator=$(ask 'Non-root operator username')
while true; do
    printf 'How do you want to provide the operator public key?\n  1) Use a public key file\n  2) Paste a public key\n  3) Generate a key on your workstation\n' >&2
    key_path=$(ask 'Select an option or enter the .pub file path' 1)
    case "$key_path" in
        1) key_path=$(ask 'Path to the operator public key (.pub)');;
        2) key_path=paste ;;
        3) key_path=generate ;;
    esac
    if [[ $key_path == paste || $key_path == generate || ( -f $key_path && -r $key_path ) ]]; then
        break
    fi
    printf 'Could not read that public key file. Choose an option or enter an existing .pub path.\n' >&2
    [[ -t 0 ]] || exit 1
done
case "$key_path" in
    generate)
        printf 'On your workstation run: ssh-keygen -t ed25519 -C oikela-operator\nKeep the private key there. Paste the resulting .pub line below.\n' >&2
        key_path=paste ;;
esac
if [[ $key_path == paste ]]; then
    key_text=$(ask 'Paste OpenSSH public key')
    [[ $key_text =~ ^(ssh-|ecdsa-|sk-)[^[:space:]]+\ [A-Za-z0-9+/]+={0,2}(\ [^[:cntrl:]]*)?$ ]] || die 'supply one bare OpenSSH public key'
    printf '%s\n' "$key_text" > "$work/operator.pub"
    key_path="$work/operator.pub"
fi
printf 'The installer records a label for the SSH key you selected so you can identify it later. The key fingerprint is recorded automatically.\n' >&2
key_ref=$(ask 'SSH key label (leave default unless you want a different label)' enrolled-operator)
printf 'Keep the installation evidence and recovery instructions somewhere accessible without the controller. This label identifies that recovery packet.\n' >&2
recovery_ref=$(ask 'Recovery packet label (leave default unless you have another reference)' owner-recovery-kit)
for value in "$node" "$name" "$bridge" "$storage" "$key_ref" "$recovery_ref"; do label "$value"; done
[[ $operator =~ ^[a-z_][a-z0-9_-]{0,30}$ && $operator != root ]] || die 'invalid operator'
for value in "$vmid" "$cores" "$memory" "$disk"; do number "$value"; done
network "$subnet"
address "$gateway"
address "$ip"
[[ -f $key_path && -r $key_path ]] || die 'cannot read operator public key'
# Never stage a private key, even if the operator accidentally selects one.
key_text=$(cat -- "$key_path")
[[ $key_text =~ ^(ssh-|ecdsa-|sk-)[^[:space:]]+\ [A-Za-z0-9+/]+={0,2}(\ [^[:cntrl:]]*)?$ ]] || die 'supply one bare OpenSSH public key'
printf '%s\n' "$key_text" > "$work/operator.pub"
unset key_text
ssh-keygen -l -f "$work/operator.pub" > "$work/operator-fingerprint.txt" || die 'invalid operator public key'
# Include other networks visible in the node and running SDN configuration.
# Operator input adds private allocations that the provider may not know about.
discovered_networks=()
if [[ -f $work/bridge-candidates.json ]]; then
    mapfile -t discovered_networks < <(jq -r '.[].cidr | strings' "$work/bridge-candidates.json")
fi
if [[ $mode == live ]]; then
    for vnet in "${vnets[@]}"; do
        [[ $vnet != "$bridge" ]] || continue
        (label "$vnet") || continue
        if pvesh get "/cluster/sdn/vnets/$vnet/subnets" --running 1 --output-format json > "$work/other-vnet-$vnet.json" 2>/dev/null &&
            jq -e 'type == "array"' "$work/other-vnet-$vnet.json" >/dev/null 2>&1; then
            mapfile -t other_networks < <(jq -r '.[].cidr | strings' "$work/other-vnet-$vnet.json")
            discovered_networks+=("${other_networks[@]}")
        fi
    done
fi
detected_reserved=()
for value in "${discovered_networks[@]}"; do
    normalized=$(canonical_network "$value") || continue
    [[ $normalized != "$subnet" ]] || continue
    if [[ " ${detected_reserved[*]} " != *" $normalized "* ]]; then
        detected_reserved+=("$normalized")
    fi
done
if (( ${#detected_reserved[@]} )); then
    printf 'Other IPv4 networks detected and reserved automatically: %s\n' "${detected_reserved[*]}" >&2
fi
while true; do
    reserved=$(ask 'Additional reserved IPv4 networks (comma or space separated, Enter if none)')
    reserved_networks=("${detected_reserved[@]}")
    read -r -a entered_networks <<< "${reserved//,/ }"
    valid=yes
    for value in "${entered_networks[@]}"; do
        if ! normalized=$(canonical_network "$value"); then
            printf 'Invalid IPv4 network: %s. Example: 10.77.20.0/24.\n' "$value" >&2
            valid=no
            break
        fi
        if [[ $normalized == "$subnet" ]]; then
            printf 'The selected controller network is already accounted for. Enter only other networks.\n' >&2
            valid=no
            break
        fi
        [[ " ${reserved_networks[*]} " == *" $normalized "* ]] || reserved_networks+=("$normalized")
    done
    [[ $valid == yes ]] && break
    [[ -t 0 ]] || exit 1
done
reserved_json=$(json_list "${reserved_networks[@]}")
cat > "$work/controller.json" <<JSON
{
  "schema": 1,
  "profile": "proxmox-controller",
  "controller_name": "$name",
  "node": "$node",
  "existing_guest_network": "$bridge",
  "guest_network": "$subnet",
  "guest_gateway": "$gateway",
  "reserved_networks": $reserved_json,
  "guest_storage": "$storage",
  "seed_image_sha512": "$seed_hash",
  "operator": "$operator",
  "operator_key_ref": "$key_ref",
  "recovery_ref": "$recovery_ref",
  "guests": {"controller": {"id": $vmid, "kind": "vm", "ip": "$ip", "cores": $cores, "memory_mib": $memory, "disk_gib": $disk}}
}
JSON

case "$mode" in
    live)
        allocated=$(ask 'Other allocated IPv4 addresses from your records (comma or space separated, Enter if none)')
        read -r -a addresses <<< "${allocated//,/ }"
        addresses+=("$gateway")
        for value in "${addresses[@]}"; do address "$value"; done
        reserve_memory=$(ask 'Host memory reserve MiB' 4096)
        reserve_disk=$(ask 'Datastore reserve GiB' 10)
        number "$reserve_memory"; number "$reserve_disk"
        cat > "$work/claims.json" <<JSON
{"allocated_ipv4": $(json_list "${addresses[@]}"), "allocated_ipv4_networks": $(json_list "$subnet" "${reserved_networks[@]}"), "reserved_memory_mib": $reserve_memory, "reserved_disk_gib": $reserve_disk}
JSON
        while true; do
            origin=$(ask 'Proxmox HTTPS URL (example: https://pve.example.net:8006)')
            origin=${origin%/}
            if [[ $origin =~ ^https://[a-zA-Z0-9.-]+(:[0-9]+)?$ ]]; then break; fi
            printf 'Enter an HTTPS URL with a host and optional port, such as https://pve.example.net:8006/.\n' >&2
            [[ -t 0 ]] || exit 1
        done
        ca=$(ask 'Trusted CA file (blank for system trust)')
        inspect=(provider inspect --url "$origin" --node "$node" --claims "$work/claims.json")
        if [[ -n $ca ]]; then
            cp -- "$ca" "$work/proxmox-ca.pem"
            ca="$work/proxmox-ca.pem"
            inspect+=(--ca-file "$ca")
        fi
        set +x
        read -r -s -p 'Existing read-only Proxmox API token (user@realm!name=secret): ' token || die 'input ended'
        printf '\n' >&2
        printf '%s\n' "$token" | "$binary" "${inspect[@]}" > "$work/snapshot.json"
        date -u +%FT%TZ > "$work/collected-at.txt"
        ;;
    staged)
        snapshot=$(ask 'Fresh staged snapshot file')
        cp -- "$snapshot" "$work/snapshot.json"
        ;;
    *) die 'choose live or staged' ;;
esac
date -u +%FT%TZ > "$work/prepared-at.txt"

args=(--binary "$binary" --binary-sha256 "$binary_hash" --image "$work/seed.qcow2"
      --image-sha512 "$seed_hash" --revision "$revision" --inventory "$work/controller.json"
      --snapshot "$work/snapshot.json" --public-key "$work/operator.pub")
wrapper="$work/release/install-controller.sh"
bash "$wrapper" "${args[@]}" > "$work/plan.json"
cat "$work/plan.json"
printf '\nConfirm the snapshot is fresh, address is unreserved, and recovery material is accessible.\n' >&2
# Keep the create-stopped recovery path available even without API access.
flow=$(choose 'Installation mode' 1 enroll stopped)
case "$flow" in
    stopped)
        approval=$(ask 'Enter approval_sha256 to create the stopped controller, or press Enter to exit')
        if [[ -z $approval ]]; then printf 'Preview saved in %s\n' "$work"; exit 0; fi
        [[ $approval =~ ^[0-9a-f]{64}$ ]] || die 'invalid approval SHA-256'
        ensure_packages qemu-img qemu-utils 'Inspect the verified controller disk image before import.'
        command -v qm >/dev/null && command -v pvesh >/dev/null || die 'Controller creation requires qm and pvesh on the Proxmox node.'
        bash "$wrapper" "${args[@]}" --approve "$approval"
        printf 'Controller stopped; evidence and verified artifacts: %s\n' "$work"
        exit 0 ;;
    enroll) ;;
    *) die 'choose enroll or stopped' ;;
esac
[[ $mode == live ]] || die 'full enrollment requires read-only API connectivity; use stopped mode for staged recovery'
command -v qm >/dev/null || die 'Controller enrollment requires qm on the Proxmox node.'
ensure_packages ssh openssh-client 'Connect to the new controller and validate its setup.' \
    qemu-img qemu-utils 'Inspect the verified controller disk image before import.' \
    timeout coreutils 'Bound the wait for Cloud-Init during enrollment.' \
    perl perl 'Read the new VM public host key over the local Proxmox serial channel.'
[[ -r $work/release/capture-controller-host-key.pl ]] || die 'release is missing the trusted host key capture helper'
# The temporary key is generated locally and never retained in the recovery packet.
# Its public half and all subsequent operations are bound to the installer approval.
secret_dir=$(mktemp -d "${TMPDIR:-/tmp}/oikela-enrollment.XXXXXXXX")
step=preapproval
serial_reader=
record_enrollment() {
    local outcome=$1
    jq -n --arg outcome "$outcome" --arg stage "$step" --arg controller "$name" \
        --argjson vm_id "$vmid" --arg release_revision "$revision" \
        --arg recorded_at "$(date -u +%FT%TZ)" \
        '{schema: 1, outcome: $outcome, stage: $stage, controller: $controller,
          vm_id: $vm_id, release_revision: $release_revision, recorded_at: $recorded_at}' \
        > "$work/.enrollment-result.tmp" &&
        mv -- "$work/.enrollment-result.tmp" "$work/enrollment-result.json"
}
cleanup() {
    local result=$?
    trap - EXIT
    if [[ -n $serial_reader ]]; then
        kill "$serial_reader" 2>/dev/null || true
        wait "$serial_reader" 2>/dev/null || true
    fi
    rm -rf -- "$secret_dir"
    unset token
    if (( result != 0 )); then
        record_enrollment interrupted || printf 'Could not save enrollment status.\n' >&2
        printf 'Installation stopped at %s. Evidence: %s.\n' "$step" "$work" >&2
        case "$step" in
            preapproval)
                printf 'No controller VM was created by this run. Resolve the issue and generate a new plan.\n' >&2 ;;
            inspect-result|operator-handoff|complete)
                printf 'Controller VM %s may already be running. The temporary key was removed. Check the recorded snapshot, console, and workstation access before retrying.\n' "$vmid" >&2 ;;
            *)
                printf 'Inspect VM %s and its task history before retrying. Check the temporary enrollment public key in Cloud-Init and guest authorized_keys, and remove it through trusted access if present.\n' "$vmid" >&2 ;;
        esac
    fi
    exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
ssh-keygen -q -t ed25519 -N '' -C oikela-temporary-enrollment -f "$secret_dir/key"
cp "$secret_dir/key.pub" "$work/enrollment.pub"
{ cat "$work/operator.pub"; printf '\n'; cat "$work/enrollment.pub"; } | sed '/^$/d' > "$work/enrollment-keys.pub"
# Include a human-readable declaration of the exact extra actions and file hashes.
cat > "$work/enrollment-plan.txt" <<PLAN
Create stopped VM $vmid on $node using the Go plan above.
Add temporary enrollment public key to Cloud-Init; verify configuration and generated data before start.
Start only VM $vmid; capture SSH host public key from its local hypervisor serial channel, wait for Cloud-Init, verify hostname $name, address $ip, gateway $gateway and operator $operator sudo.
Install verified executable at /usr/local/bin/oikela and inspect $origin using existing read-only audit credential.
Remove temporary enrollment key from guest and VM configuration; confirm operator workstation login.
PLAN
printf '%s\n' "$origin" > "$work/provider-origin.txt"
sha256sum < "${BASH_SOURCE[0]}" > "$work/launcher-sha256.txt"
sha256sum < "$work/release/capture-controller-host-key.pl" > "$work/host-key-capture-sha256.txt"
bound_files=(host-key-capture-sha256.txt provider-origin.txt launcher-sha256.txt artifacts.txt plan.json controller.json snapshot.json claims.json operator.pub enrollment.pub enrollment-keys.pub enrollment-plan.txt)
[[ -z $ca ]] || bound_files+=(proxmox-ca.pem)
(cd "$work"; sha256sum "${bound_files[@]}" > enrollment.sha256)
cat "$work/enrollment-plan.txt"
printf 'Full plan and file checksums saved in %s\n' "$work" >&2
read -r full_approval _ < <(sha256sum "$work/enrollment.sha256")
printf 'Enrollment approval SHA-256: %s\n' "$full_approval"
approval=$(ask 'Enter enrollment approval SHA-256 to install, or press Enter to exit')
if [[ -z $approval ]]; then printf 'Preview saved in %s\n' "$work"; exit 0; fi
[[ $approval == "$full_approval" ]] || die 'enrollment approval mismatch'
verify sha256sum "$full_approval" "$work/enrollment.sha256"
(cd "$work"; sha256sum -c enrollment.sha256)
verify sha256sum "$package_hash" "$work/release.tar.gz"
verify sha256sum "$binary_hash" "$binary"
verify sha512sum "$seed_hash" "$work/seed.qcow2"
read -r capture_hash _ < "$work/host-key-capture-sha256.txt"
verify sha256sum "$capture_hash" "$work/release/capture-controller-host-key.pl"
go_approval=$(sed -n 's/^  "approval_sha256": "\([0-9a-f]*\)"$/\1/p' "$work/plan.json")
[[ $go_approval =~ ^[0-9a-f]{64}$ ]] || die 'invalid Go approval'
step=create
# Re-render the reviewed plan with a fresh audit read before creating anything.
printf '%s\n' "$token" | "$binary" "${inspect[@]}" > "$work/rechecked-snapshot.json"
if ! cmp -s "$work/snapshot.json" "$work/rechecked-snapshot.json"; then
    # Capacity counters fluctuate even when allocations are unchanged. Reject
    # changes to topology/claims and re-run Go preflight on current capacity.
    for input in snapshot rechecked-snapshot; do
        jq -S 'del(.available_memory_mib) | .storage |= with_entries(.value |= del(.available_gib))' "$work/$input.json" > "$work/$input-stable.json"
    done
    cmp -s "$work/snapshot-stable.json" "$work/rechecked-snapshot-stable.json" || die 'snapshot allocations changed; prepare and approve a fresh plan'
    "$binary" bootstrap --revision "$revision" --inventory "$work/controller.json" --snapshot "$work/rechecked-snapshot.json" --public-key "$work/operator.pub" > "$work/rechecked-plan.json"
fi
bash "$wrapper" "${args[@]}" --approve "$go_approval"
step=cloud-init
qm set "$vmid" --sshkeys "$work/enrollment-keys.pub"
qm cloudinit update "$vmid"
qm config "$vmid" > "$work/vm-config.txt"
for part in user network meta; do qm cloudinit dump "$vmid" "$part" > "$work/cloudinit-$part.txt"; done
[[ $(qm status "$vmid") == 'status: stopped' ]] || die 'candidate not stopped'
for setting in "name: $name" "cores: $cores" "memory: $memory" 'onboot: 0' 'boot: order=scsi0' 'citype: nocloud' "ciuser: $operator"; do
    grep -Fxq "$setting" "$work/vm-config.txt" || die "configuration mismatch: $setting"
done
grep -Fxq "ipconfig0: ip=$ip/${subnet##*/},gw=$gateway" "$work/vm-config.txt" || die 'IP configuration mismatch'
grep -Eq "^net0: virtio=[^,]+,bridge=$bridge(,|$)" "$work/vm-config.txt" || die 'network device mismatch'
for value in "$ip" "$gateway"; do grep -Fq "$value" "$work/cloudinit-network.txt" || die 'Cloud-Init network mismatch'; done
grep -Eq "^user: ['\"]?$operator['\"]?$" "$work/cloudinit-user.txt" || die 'Cloud-Init operator mismatch'
for key_file in operator.pub enrollment.pub; do
    read -r key_type key_data _ < "$work/$key_file"
    [[ -n $key_data ]] && grep -Fq "$key_type $key_data" "$work/cloudinit-user.txt" || die 'Cloud-Init key mismatch'
done
grep -Eq "^scsi0: $storage:.*size=${disk}G(,|$)" "$work/vm-config.txt" || die 'disk mismatch'
# Proxmox NoCloud normally puts hostname in user-data and only the
# instance ID in metadata. Check every explicit hostname field, if present.
hostname_checked=no
for part in user meta; do
    if grep -Eq '^(hostname|local-hostname):' "$work/cloudinit-$part.txt"; then
        if grep -E '^(hostname|local-hostname):' "$work/cloudinit-$part.txt" |
            grep -Evq "^(hostname|local-hostname): ['\" ]?$name['\" ]?$"; then
            die "Cloud-Init hostname mismatch in $part data"
        fi
        hostname_checked=yes
    fi
done
[[ $hostname_checked == yes ]] || die 'Cloud-Init hostname missing from generated data'
step=boot
grep -Fxq 'serial0: socket' "$work/vm-config.txt" || die 'controller serial socket configuration mismatch'
serial_socket="/var/run/qemu-server/$vmid.serial0"
[[ ! -e $serial_socket ]] || die 'candidate serial socket already exists before boot'
printf 'Starting controller and retrieving its public host key automatically.\n' >&2
perl "$work/release/capture-controller-host-key.pl" "$serial_socket" 300 > "$work/host-public-key.txt" &
serial_reader=$!
qm start "$vmid"
step=host-verification
if ! wait "$serial_reader"; then
    serial_reader=
    die 'Could not verify the new controller host key through its serial channel.'
fi
serial_reader=
host_key=$(cat "$work/host-public-key.txt")
[[ $host_key =~ ^ssh-ed25519\ [A-Za-z0-9+/]+={0,2}$ ]] || die 'invalid controller host public key'
ssh-keygen -l -f "$work/host-public-key.txt" > "$work/host-key-fingerprint.txt" || die 'invalid controller host public key'
printf '%s %s\n' "$ip" "$host_key" > "$secret_dir/known_hosts"
ssh_opts=(-i "$secret_dir/key" -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$secret_dir/known_hosts" -o GlobalKnownHostsFile=/dev/null -o ConnectTimeout=5)
remote() { ssh "${ssh_opts[@]}" "$operator@$ip" "$@"; }
step=ssh-readiness
printf 'Controller host key verified. Waiting for SSH and Cloud-Init at %s.\n' "$ip" >&2
if command -v ip >/dev/null; then
    ip -4 route get "$ip" > "$work/host-route-to-controller.txt" 2>&1 || true
fi
deadline=$((SECONDS + 300))
while true; do
    remaining=$((deadline - SECONDS))
    if (( remaining <= 0 )); then
        if command -v ip >/dev/null; then
            ip -4 neigh show to "$ip" > "$work/host-neighbor-to-controller.txt" 2>&1 || true
        fi
        if [[ -s $work/ssh-readiness-error.txt ]]; then cat "$work/ssh-readiness-error.txt" >&2; fi
        die "SSH readiness timed out for $ip:22. Check the Proxmox host route and candidate VM network."
    fi
    if LC_ALL=C timeout "$remaining" ssh "${ssh_opts[@]}" "$operator@$ip" cloud-init status --wait --format json \
        </dev/null > "$work/cloud-init-status.txt" 2> "$work/ssh-readiness-error.txt"; then
        jq -e '.status == "done" and .errors == []' "$work/cloud-init-status.txt" >/dev/null ||
            die 'Cloud-Init returned success without a completed, error-free status.'
        break
    else
        status=$?
    fi
    if (( status == 2 )) &&
        jq -e '.status == "done" and .errors == []' "$work/cloud-init-status.txt" >/dev/null; then
        printf 'Cloud-Init finished with recoverable issues. Checking controller hostname, network, and sudo.\n' >&2
        jq -c '.recoverable_errors // {}' "$work/cloud-init-status.txt" >&2
        break
    fi
    if (( status == 255 )) &&
        grep -Eq 'Connection (timed out|refused|reset)|No route to host' "$work/ssh-readiness-error.txt"; then
        sleep 5
        continue
    fi
    if [[ -s $work/ssh-readiness-error.txt ]]; then cat "$work/ssh-readiness-error.txt" >&2; fi
    if [[ -s $work/cloud-init-status.txt ]]; then cat "$work/cloud-init-status.txt" >&2; fi
    if (( status == 124 )); then
        die "SSH or Cloud-Init did not finish within the readiness deadline for $ip:22."
    fi
    die "SSH or Cloud-Init readiness failed (exit $status). See the captured output."
done
step=guest-verification
[[ $(remote hostname -s </dev/null) == "$name" ]] || die 'guest hostname mismatch'
remote ip -4 -o address show </dev/null > "$work/guest-address.txt"
grep -Fq " $ip/${subnet##*/} " "$work/guest-address.txt" || die 'guest address mismatch'
remote ip -4 route show default </dev/null > "$work/guest-route.txt"
grep -Fq "default via $gateway " "$work/guest-route.txt" || die 'guest route mismatch'
remote sudo -n true </dev/null
step=runtime
remote 'sudo -n install -m 755 /dev/stdin /usr/local/bin/oikela' < "$binary"
read -r installed_hash _ < <(remote sha256sum /usr/local/bin/oikela </dev/null)
[[ $installed_hash == "$binary_hash" ]] || die 'installed binary checksum mismatch'
# Stage public configuration only; the token travels exclusively on standard input.
remote 'umask 077; mkdir -p ~/.config/oikela; cat > ~/.config/oikela/claims.json' < "$work/claims.json"
remote_ca=
if [[ -n $ca ]]; then
    remote 'umask 077; cat > ~/.config/oikela/proxmox-ca.pem' < "$ca"
    remote_ca=' --ca-file ~/.config/oikela/proxmox-ca.pem'
fi
# Quote the origin before passing it to the guest shell.
[[ $origin =~ ^https://[a-zA-Z0-9.-]+(:[0-9]+)?$ ]] || die 'unsupported API origin'
step=inspection
audit_ok=yes
if ! printf '%s\n' "$token" | remote "/usr/local/bin/oikela provider inspect --url $origin --node $node --claims ~/.config/oikela/claims.json$remote_ca" > "$work/controller-snapshot.json"; then
    audit_ok=no
fi
unset token
step=remove-enrollment-key
qm set "$vmid" --sshkeys "$work/operator.pub"
qm cloudinit update "$vmid"
# Remove only the exact temporary key line; preserve the operator key.
read -r _ enrollment_data _ < "$work/enrollment.pub"
qm cloudinit dump "$vmid" user > "$work/cloudinit-user-final.txt"
read -r operator_type operator_data _ < "$work/operator.pub"
grep -Fq "$operator_type $operator_data" "$work/cloudinit-user-final.txt" || die 'operator key missing from final Cloud-Init'
if grep -Fq "$enrollment_data" "$work/cloudinit-user-final.txt"; then die 'temporary key still in Cloud-Init'; fi
remote "set -eu; f=\$HOME/.ssh/authorized_keys; t=\$(mktemp \"\$HOME/.ssh/authorized_keys.XXXXXXXX\"); awk '\$2 != \"$enrollment_data\"' \"\$f\" > \"\$t\"; chmod 600 \"\$t\"; mv \"\$t\" \"\$f\"; if grep -Fq '$enrollment_data' \"\$f\"; then exit 1; fi; grep -Fq '$operator_data' \"\$f\"" </dev/null
# Fail audit only after removing the temporary identity from both targets.
step=inspect-result
[[ $audit_ok == yes ]] || die 'controller API verification failed after temporary key removal'
# The inspection must report this node and include the new controller ID.
jq -e --arg node "$node" --argjson id "$vmid" '.node == $node and .online == true and (.cluster_guest_ids | index($id) != null)' "$work/controller-snapshot.json" >/dev/null || die 'controller provider inspection did not see the reviewed VM'
step=operator-handoff
printf 'From your workstation verify: ssh %s@%s (then sudo -n true).\n' "$operator" "$ip" >&2
[[ $(ask_yes_no 'Did operator SSH and sudo succeed?' no) == yes ]] || die 'operator access not confirmed'
step=complete
record_enrollment verified
printf 'Installed %s (VM %s) at %s; SSH: %s@%s; runtime SHA-256: %s.\nRecovery evidence: %s (copy off-host; retain audit credential separately).\n' "$name" "$vmid" "$ip" "$operator" "$ip" "$binary_hash" "$work"
