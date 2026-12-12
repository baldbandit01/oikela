"""Private release train. No stable, update, delete, or overwrite operation."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from urllib.parse import quote

REPO = "baldbandit01/oikela"
TRAIN = "0.3.0"
PATTERN = re.compile(r"v" + re.escape(TRAIN) + r"-rc\.([1-9][0-9]{0,8})")
SHA = os.getenv("GITHUB_SHA")
RUN = os.getenv("GITHUB_RUN_ID")
ROOT = Path(__file__).resolve().parents[2]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def api(path, method="GET", **fields):
    args = ["gh", "api", "--hostname", "github.com", f"repos/{REPO}/{path}".rstrip("/"), "-X", method]
    if fields:
        args += ["--input", "-"]
    return json.loads(subprocess.check_output(args, input=json.dumps(fields).encode() if fields else None))


def pages(path):
    page = 1
    while True:
        batch = api(f"{path}?per_page=100&page={page}")
        require(isinstance(batch, list), "Invalid GitHub list")
        yield from batch
        if len(batch) < 100:
            return
        page += 1


def guard():
    require(os.environ["GITHUB_REPOSITORY"] == REPO and os.environ["GITHUB_REF"] == "refs/heads/main"
            and os.environ["GITHUB_EVENT_NAME"] in ("push", "workflow_dispatch")
            and re.fullmatch("[0-9a-f]{40}", SHA) and RUN.isdigit(), "Only integrated main is eligible")
    require(api("")["visibility"] == "private", "Stop publication. Private repository required")
    require(api("git/ref/heads/main")["object"]["sha"] == SHA, "Main changed. Qualify the new head")
    require(any(p["merged_at"] and p["merge_commit_sha"] == SHA and p["base"]["ref"] == "main"
                for p in pages(f"commits/{SHA}/pulls")), "Expected a merged main PR")


def allocate(tags, releases, run):
    marker = f"<!-- oikela-run {run} -->"
    prior = [r["tag_name"] for r in releases if (r["body"] or "").startswith(marker)]
    require(len(prior) <= 1, "Ambiguous run history")
    names = set(tags) | {r["tag_name"] for r in releases}
    require("v"+TRAIN not in names, "Train closed. Review next version")
    numbers = [int(m[1]) for name in names if (m := PATTERN.fullmatch(name))]
    tag = prior[0] if prior else f"v{TRAIN}-rc.{max(numbers, default=0)+1}"
    require(PATTERN.fullmatch(tag), "Invalid RC number")
    return tag


def plan():
    guard()
    tag = allocate([t["name"] for t in pages("tags")], list(pages("releases")), RUN)
    with open(os.environ["GITHUB_OUTPUT"], "a") as out:
        print("version="+tag[1:], file=out)


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def inspect(kit, version, sha):
    require(PATTERN.fullmatch("v"+version), "Only numbered candidates")
    names = {"RELEASE", "RELEASE-NOTES.md", "get-oikela.sh", "get-oikela.ps1", "setup-controller.sh"}
    names.update(f"oikela-{version}-{s}" for s in ("linux-amd64.tar.gz", "windows-amd64.zip", "source.tar.gz"))
    names.update({n+".sha256" for n in names})
    require({p.name for p in kit.iterdir()} == names | {"SHA256SUMS"}
            and all(p.is_file() and not p.is_symlink() for p in kit.iterdir()), "Unexpected kit inventory")
    hashes = {n: digest(kit/n) for n in names}
    manifest = "".join(f"{hashes[n]}  {n}\n" for n in sorted(names))
    require((kit/"SHA256SUMS").read_bytes() == manifest.encode(), "Manifest mismatch")
    for n in names:
        if n.endswith(".sha256"):
            require((kit/n).read_text() == f"{hashes[n[:-7]]}  {n[:-7]}\n", "Sidecar mismatch")
    metadata = (kit/"RELEASE").read_text().splitlines()
    require(metadata[:2] == ["version="+version, "binary_revision="+sha]
            and "source_sha256="+hashes[f"oikela-{version}-source.tar.gz"] in metadata,
            "Wrong candidate metadata")
    require((kit/"RELEASE-NOTES.md").read_text() == notes(version), "Unreviewed notes")
    hashes["SHA256SUMS"] = digest(kit/"SHA256SUMS")
    return hashes


def notes(version):
    require(PATTERN.fullmatch("v"+version), "Invalid version")
    return (ROOT/f"docs/v{TRAIN}-rc.1.md").read_text().strip().replace(TRAIN+"-rc.1", version)


def upload(rid, path):
    # Fixed HTTPS host. Do not follow upload redirects or log request headers.
    conn = http.client.HTTPSConnection("uploads.github.com", timeout=240)
    try:
        conn.request("POST", f"/repos/{REPO}/releases/{int(rid)}/assets?name={quote(path.name)}",
                     path.read_bytes(), {"Authorization": "Bearer "+os.environ["GH_TOKEN"],
                                         "Content-Type": "application/octet-stream"})
        response = conn.getresponse()
        require(response.status == 201, f"Upload {path.name} returned {response.status}. Inspect draft")
    finally:
        conn.close()


def validate_assets(release, hashes, partial=False):
    seen = set()
    for a in release["assets"]:
        name = a["name"]
        require(name in hashes and name not in seen and a["state"] == "uploaded"
                and a["digest"] == "sha256:"+hashes[name], "Unexpected, incomplete or altered asset")
        seen.add(name)
    require(partial or seen == set(hashes), "Missing release assets")
    return seen


def publish(kit, version, expected):
    guard()
    tag = "v"+version
    hashes = inspect(kit, version, SHA)
    require(hashes["SHA256SUMS"] == expected, "Artifact changed since qualification")
    body = (f"<!-- oikela-run {RUN} -->\n{notes(version)}\n\nCommit `{SHA}`\n\n"
            f"SHA256SUMS `{expected}`\n\n[Installation](https://github.com/{REPO}/blob/{SHA}/docs/prerelease.md)")
    releases = [r for r in pages("releases") if r["tag_name"] == tag]
    require(len(releases) <= 1, "Ambiguous release")
    ref = [r for r in api("git/matching-refs/tags/"+tag) if r["ref"] == "refs/tags/"+tag]
    if not releases:
        require(not ref, "Existing tag. Never reuse it")
        releases = [api("releases", "POST", tag_name=tag, target_commitish=SHA, name=tag,
                        prerelease=True, draft=True, make_latest="false", body=body)]
    release = releases[0]
    path = f"releases/{release['id']}"

    def checked():
        r = api(path)
        require(r["prerelease"] and r["tag_name"] == tag and r["target_commitish"] == SHA
                and r["name"] == tag and r["body"].replace("\r\n", "\n") == body, "Release ownership mismatch")
        return r

    release = checked()
    if release["draft"]:
        require(not ref, "Tag already exists for draft")
        seen = validate_assets(release, hashes, partial=True)
        for name in sorted(hashes.keys()-seen):
            require(api("")["visibility"] == "private", "Visibility changed")
            upload(release["id"], kit/name)
        release = checked()
        require(release["draft"], "Draft changed")
        validate_assets(release, hashes)
        guard()
        require(not any(r["ref"] == "refs/tags/"+tag for r in api("git/matching-refs/tags/"+tag)),
                "Tag collision")
        # GitHub creates the permanent tag at the exact commit on publication.
        api(path, "PATCH", draft=False, prerelease=True, make_latest="false")
    release = checked()
    require(not release["draft"] and release["published_at"], "Publication incomplete")
    require(api("git/ref/tags/"+tag)["object"]["sha"] == SHA, "Wrong tag target")
    validate_assets(release, hashes)
    with tempfile.TemporaryDirectory() as dest:
        subprocess.run(["gh", "release", "download", tag, "--repo", "github.com/"+REPO, "--dir", dest], check=True)
        require(inspect(Path(dest), version, SHA) == hashes, "Published bytes differ")
    print("Verified", release["html_url"], SHA, expected)


if __name__ == "__main__":
    match sys.argv[1:]:
        case ["plan"]:
            plan()
        case ["notes", version]:
            print(notes(version))
        case ["check", kit, version]:
            print(inspect(Path(kit), version, subprocess.check_output(["git","rev-parse","HEAD"], text=True).strip())["SHA256SUMS"])
        case ["publish", kit, version, expected]:
            publish(Path(kit), version, expected)
        case _:
            raise SystemExit("Expected plan, notes, check or publish")
