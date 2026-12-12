#!/usr/bin/env bash
# Resolve on a workstation. Never run GitHub authentication on the provider.
set -euo pipefail
umask 077
die() { echo "Oikela: $*" >&2; exit 1; }
(( EUID != 0 )) || die 'Stage as a regular workstation user.'
repo=baldbandit01/oikela
channel=${1:-stable}
[[ $# == 0 ]] || shift
number='(0|[1-9][0-9]{0,8})'
stable="^v$number[.]$number[.]$number"
experimental="$stable-(alpha|beta|rc)[.][1-9][0-9]{0,8}$"
active='^v0[.]4[.]0-alpha[.][1-9][0-9]{0,8}$'
access='Check the channel and repository access. For private builds use gh auth login on this workstation.'
api() {
    if [[ ${OIKELA_PUBLIC:-0} == 1 ]]; then
        curl -qfsSL --proto '=https' --proto-redir '=https' -H "Accept: $2" "https://api.github.com/repos/$repo/$1"
    else
        gh api --hostname github.com -H "Accept: $2" "repos/$repo/$1"
    fi || die "$access"
}
json() { api "$1" application/vnd.github+json; }
case "$channel" in
    stable) endpoint=releases/latest ;;
    prerelease)
        page=1
        tags=()
        while :; do
            batch=$(json "releases?per_page=100&page=$page")
            jq -e 'type=="array" and length<=100' <<<"$batch" >/dev/null || die 'Invalid release page.'
            found=$(jq -r '.[] | select(.draft == false and .prerelease == true and .published_at)
                | .tag_name | strings | select(test("[[:cntrl:]]") | not)' <<<"$batch")
            while IFS= read -r tag; do
                if [[ $tag =~ $active ]]; then tags+=("$tag"); fi
            done <<<"$found"
            [[ $(jq length <<<"$batch") == 100 ]] || break
            ((page+=1))
        done
        (( ${#tags[@]} )) || die "No published alpha on the active line. $access"
        channel=$(printf '%s\n' "${tags[@]}" | sort -V | tail -1)
        endpoint=releases/tags/$channel ;;
    *) [[ $channel =~ $stable$ || $channel =~ $experimental ]] || die 'Choose stable, prerelease or an exact version tag.'
       endpoint=releases/tags/$channel ;;
esac
release=$(json "$endpoint")
tag=$(jq -er 'select(.draft == false and .published_at) | .tag_name | strings | select(test("[[:cntrl:]]") | not)' <<<"$release") || die "$access"
pre=false
if [[ $tag =~ $experimental ]]; then pre=true; else [[ $tag =~ $stable$ ]] || die 'Invalid version.'; fi
[[ $channel == "$tag" || ($channel == stable && $pre == false) ]] || die 'Unexpected release channel.'
jq -e --argjson pre "$pre" '.prerelease == $pre' <<<"$release" >/dev/null || die 'Wrong prerelease flag.'
kit=$(mktemp -d ./oikela-"$tag".XXXXXXXX)
archive=oikela-${tag#v}-linux-amd64.tar.gz
for name in get-oikela.sh "$archive"; do
    asset=$(jq -ce --arg n "$name" '[.assets[] | select(.name==$n)] | select(length==1) | .[0] | select(.state=="uploaded")' <<<"$release") || die "Missing $name"
    id=$(jq -r .id <<<"$asset")
    hash=$(jq -r .digest <<<"$asset")
    [[ $id =~ ^[0-9]+$ && $hash =~ ^sha256:[0-9a-f]{64}$ ]] || die 'Missing GitHub asset digest.'
    api "releases/assets/$id" application/octet-stream > "$kit/$name"
    printf '%s  %s\n' "${hash#sha256:}" "$kit/$name" | sha256sum -c -
done
echo "Selected $tag. Keep $kit for offline use."
unset GH_TOKEN GITHUB_TOKEN GH_ENTERPRISE_TOKEN GITHUB_ENTERPRISE_TOKEN
exec sh "$kit/get-oikela.sh" --archive "$kit/$archive" "$@"
