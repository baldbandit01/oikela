"""Opt-in public alpha train. No stable, update, delete, or overwrite operation."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import runpy
import subprocess
import sys
import tempfile
import time
from datetime import datetime
from urllib.parse import quote
from zoneinfo import ZoneInfo

REPO = "baldbandit01/oikela"
REPO_ID = 1473505382
TRAIN = "0.4.0-alpha"
# Owner pause under #74. Re-enabling publication requires a separately
# authorized, reviewed source change; repository variables cannot lift it.
PUBLICATION_PAUSED = True
PATTERN = re.compile(r"v" + re.escape(TRAIN) + r"\.([1-9][0-9]{0,8})")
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


def public_alpha():
    if os.getenv("OIKELA_PUBLIC_ALPHA") != "v"+TRAIN:
        return False
    repo = api("")
    return (repo.get("id") == REPO_ID and repo.get("full_name") == REPO
            and repo.get("visibility") == "public" and repo.get("default_branch") == "main")


def guard():
    require(not PUBLICATION_PAUSED, "Public alpha publication is paused")
    require(os.environ["GITHUB_REPOSITORY"] == REPO and os.environ["GITHUB_REF"] == "refs/heads/main"
            and os.environ["GITHUB_EVENT_NAME"] in ("push", "workflow_dispatch", "schedule")
            and re.fullmatch("[0-9a-f]{40}", SHA) and RUN.isdigit(), "Only integrated main is eligible")
    require(public_alpha(), "Public alpha disabled or repository changed")
    require(api("git/ref/heads/main")["object"]["sha"] == SHA, "Main changed. Qualify the new head")
    require(any(p["merged_at"] and p["merge_commit_sha"] == SHA and p["base"]["ref"] == "main"
                for p in pages(f"commits/{SHA}/pulls")), "Expected a merged main PR")


# Run 49091191617 lost main after uploading. Reserve its number permanently,
# even for read-only planning tokens that cannot see unpublished releases.
RESERVED = "v0.4.0-alpha.3"
INTERRUPTED = "v0.4.0-alpha.13"
RESERVATIONS = {
    RESERVED: (480250566, "c4d99a41b24275d1fa109405b5ce77ac5a8261c0",
               "72bd839d8e21f30d17d638630b08310e2250436e88f83647846833a8c439d273"),
    INTERRUPTED: (490583773, "2b4076cef4d2050b68a72764d00ca428381191b0",
                  "f43d3445a5e3bae8f7b1790f931382a40dfdacb5c9e8a0ef84f3daf73579c742"),
}


def draft_fingerprint(release):
    assets = sorted((a["name"], a["state"], a["digest"]) for a in release["assets"])
    return hashlib.sha256(json.dumps([release["body"], assets]).encode()).hexdigest()


# A protected publisher can attest only to the exact interrupted draft it checked.
# The next immutable release carries that pin beyond Actions artifact retention.
RECEIPT = re.compile(r"oikela-interrupted-(v0\.4\.0-alpha\.[1-9][0-9]{0,8})-([0-9a-f]{64})")


def snapshot(r):
    return hashlib.sha256(json.dumps([
        r["id"], r["name"], r["tag_name"], r["target_commitish"], r["author"]["id"],
        r["draft"], r["prerelease"], draft_fingerprint(r),
    ]).encode()).hexdigest()


def record_interruption(release):
    require(release["author"]["id"] == 371574101 and release["target_commitish"] == SHA
            and release["draft"] and release["prerelease"], "Unrecognized publisher draft")
    name = f'oikela-interrupted-{release["tag_name"]}-{snapshot(release)}'
    require(RECEIPT.fullmatch(name), "Invalid interruption receipt")
    with open(os.environ["GITHUB_OUTPUT"], "a") as out:
        print("receipt="+name, file=out)


def interrupted(last, releases, tags, publisher):
    pins = {}
    for r in releases:
        if not (r.get("immutable") and not r["draft"] and PATTERN.fullmatch(r["tag_name"])):
            continue
        for line in (r.get("body") or "").splitlines():
            if not (line.startswith("<!-- ") and line.endswith(" -->")):
                continue
            match = RECEIPT.fullmatch(line.removeprefix("<!-- ").removesuffix(" -->"))
            if match:
                require(match[1] not in pins and int(PATTERN.fullmatch(match[1])[1]) <
                        int(PATTERN.fullmatch(r["tag_name"])[1]), "Invalid saved reservation")
                pins[match[1]] = match[2]

    pending = {}
    targets = {}
    # Limit discovery to recent artifacts. Missing evidence cannot excuse a visible draft.
    if last:
        floor = int(PATTERN.fullmatch(last["tag_name"])[1])
        for a in api("actions/artifacts?per_page=100")["artifacts"]:
            match = RECEIPT.fullmatch(a["name"])
            if not match or a["expired"] or int(PATTERN.fullmatch(match[1])[1]) <= floor:
                continue
            source = a["workflow_run"]
            if not source or source["head_branch"] != "main" or source["head_repository_id"] != REPO_ID:
                continue
            run = api(f'actions/runs/{int(source["id"])}')
            if (run["head_sha"] == SHA or run["head_sha"] != source["head_sha"]
                    or run["path"] != ".github/workflows/candidate.yml"
                    or run["event"] not in ("push", "schedule", "workflow_dispatch")
                    or run["conclusion"] != "failure" or run["head_branch"] != "main"):
                continue
            jobs = api(f'actions/runs/{run["id"]}/jobs')["jobs"]
            if not any(j["name"] == "publish" and j["conclusion"] == "failure"
                       and any(s["name"] == "Save interrupted upload receipt" and s["conclusion"] == "success"
                               for s in j["steps"]) for j in jobs):
                continue
            require(match[1] not in pending or pending[match[1]] == match[2], "Conflicting receipts")
            pending[match[1]] = match[2]
            targets[match[1]] = run["head_sha"]

    for name, fingerprint in (pins | pending).items():
        rows = [r for r in releases if r["tag_name"] == name]
        require(name not in tags and name not in RESERVATIONS and len(rows) <= 1, "Reservation collision")
        if rows or publisher:
            require(rows and rows[0]["draft"] and rows[0]["prerelease"]
                    and rows[0]["target_commitish"] != SHA and snapshot(rows[0]) == fingerprint
                    and (name not in targets or rows[0]["target_commitish"] == targets[name]),
                    "Interrupted draft missing or changed")
    return pins | pending, sorted(f"<!-- oikela-interrupted-{k}-{v} -->" for k, v in pending.items())


def allocate(tags, releases, automatic=()):
    releases = [r for r in releases if r["tag_name"] not in automatic]
    names = set(tags) | set(automatic) | {r["tag_name"] for r in releases}
    require(not any(re.fullmatch(r"v0\.4\.0(?:-(beta|rc)\.[0-9]+)?", n) for n in names),
            "Alpha line closed")
    numbers = [int(m[1]) for name in names if (m := PATTERN.fullmatch(name))]
    number = max(numbers, default=0)
    drafts = [r for r in releases if PATTERN.fullmatch(r["tag_name"]) and r["draft"]]
    for name, (rid, commit, fingerprint) in RESERVATIONS.items():
        reserved = [r for r in releases if r["tag_name"] == name]
        require(name not in tags and len(reserved) <= 1, "Reserved draft collision")
        if reserved:
            old = reserved[0]
            require(old["draft"] and old["prerelease"] and old["id"] == rid
                    and old["target_commitish"] == commit and draft_fingerprint(old) == fingerprint,
                    f"Interrupted {name} changed. Inspect before continuing")
            drafts.remove(old)
    if drafts:
        require(len(drafts) == 1 and drafts[0]["target_commitish"] == SHA and
                drafts[0]["tag_name"] == f"v{TRAIN}.{number}" and drafts[0]["tag_name"] not in tags,
                "Unresolved draft. Inspect before continuing")
        return drafts[0]["tag_name"]
    while f"v{TRAIN}.{number+1}" in RESERVATIONS:
        number += 1
    require(number < 999999999, "Alpha number exhausted")
    return f"v{TRAIN}.{number+1}"


def changes(base):
    # Use the same source inventory as git archive. Ignore revision and generated notes.
    inputs = runpy.run_path(str(ROOT/"bootstrap/package_release.py"))["INPUTS"]
    subprocess.run(["git", "merge-base", "--is-ancestor", base, SHA], check=True)
    paths = subprocess.check_output(
        ["git", "diff", "--no-renames", "--name-only", "-z", base, SHA, "--", *inputs])
    return paths.decode().split("\0")[:-1]


def eligible(paths, event):
    if event == "push":
        return any(p.startswith(("bootstrap/", "cmd/", "internal/", "brand/dist/"))
                   and not p.endswith(("_test.go", ".md", ".txt")) for p in paths)
    return bool(paths) and event in ("schedule", "workflow_dispatch")


def verified(release):
    # The original run includes both workstation retrieval jobs. Failed runs
    # may have been recovered by a later read-only verification of that tag.
    marker = re.match(r"<!-- oikela-run ([0-9]+) -->", release["body"] or "")
    require(marker, "Unknown publisher")
    run = api("actions/runs/"+marker[1])
    require(run["head_sha"] == release["target_commitish"] and run["head_branch"] == "main"
            and run["path"] == ".github/workflows/candidate.yml", "Wrong qualification run")
    if run["conclusion"] == "success":
        if release["tag_name"] == "v0.3.0-rc.1":
            return True
        jobs = api(f"actions/runs/{marker[1]}/jobs")["jobs"]
        if any(j["name"] == "Delivered "+release["tag_name"] and
               j["conclusion"] == "success" for j in jobs):
            return True
    page = 1
    while True:
        runs = api("actions/workflows/candidate.yml/runs?branch=main&status=success"
                   f"&per_page=100&page={page}")["workflow_runs"]
        for item in runs:
            if item["created_at"] < run["created_at"]:
                return False
            if item["event"] in ("schedule", "workflow_dispatch", "push"):
                jobs = api(f"actions/runs/{item['id']}/jobs")["jobs"]
                if any(j["name"] == "Delivered "+release["tag_name"] and
                       j["conclusion"] == "success" for j in jobs):
                    return True
        if len(runs) < 100:
            return False
        page += 1


def decision(receipts=None):
    guard()
    releases = list(pages("releases"))
    tags = {t["name"] for t in pages("tags")}
    published = [r for r in releases if not r["draft"] and PATTERN.fullmatch(r["tag_name"])]
    last = max(published, key=lambda r: int(PATTERN.fullmatch(r["tag_name"])[1]), default=None)
    automatic, pending = interrupted(last, releases, tags, receipts is not None)
    if receipts is not None:
        receipts.extend(pending)
    tag = allocate(tags, releases, automatic)
    if not last:
        last = next(r for r in releases if r["tag_name"] == "v0.3.0-rc.1")
    base = last["target_commitish"]
    require(re.fullmatch("[0-9a-f]{40}", base) and last["prerelease"] and last["published_at"] and last["immutable"]
            and api("git/ref/tags/"+last["tag_name"])["object"]["sha"] == base,
            "Invalid baseline release")
    if not verified(last):
        require(PATTERN.fullmatch(last["tag_name"]), "Review historical RC verification")
        return "retry", last["tag_name"][1:], ""
    paths = changes(base)
    event = os.environ["GITHUB_EVENT_NAME"]
    if event == "push" and os.getenv("BEFORE"):
        # Only this push can make a change urgent. The nightly comparison stays cumulative.
        recent = set(changes(os.environ["BEFORE"]))
        paths = [path for path in paths if path in recent]
    # The recovery PR changes the shipped release guide. Catch up the pending
    # alpha.12 delta on that push without accelerating later docs-only pushes.
    recovery = event == "push" and tag == "v0.4.0-alpha.14" and "docs/releases.md" in paths
    if recovery or eligible(paths, event):
        return "build", tag[1:], base
    if event == "push":
        return "test", TRAIN+".1", ""
    return "skip", "", ""


def plan():
    base = ""
    event = os.environ["GITHUB_EVENT_NAME"]
    if (event not in ("push", "schedule", "workflow_dispatch")
            or os.environ["GITHUB_REPOSITORY"] != REPO
            or os.getenv("GITHUB_REF") != "refs/heads/main" or not public_alpha()):
        mode, version = "test", TRAIN+".1"
    elif event == "schedule" and not scheduled(os.environ["CRON"], datetime.now(ZoneInfo("America/Denver"))):
        mode, version = "skip", ""
    elif PUBLICATION_PAUSED:
        mode, version = "test", TRAIN+".1"
    else:
        mode, version, base = decision()
    print("Candidate plan", mode, version)
    with open(os.environ["GITHUB_OUTPUT"], "a") as out:
        if base:
            print("notes_base="+base, file=out)
        print("mode="+mode, "version="+version, sep="\n", file=out)


def scheduled(cron, now):
    # Pick the correct UTC trigger even when a queued job starts late.
    return int(cron.split()[1]) == 3 - now.utcoffset().total_seconds() / 3600


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def inspect(kit, version, sha, check_notes=True, legacy=False):
    require(PATTERN.fullmatch("v"+version), "Only numbered candidates")
    names = {"RELEASE", "RELEASE-NOTES.md", "get-oikela.sh", "get-oikela.ps1", "setup-controller.sh"}
    if not legacy:
        names.update({"oikela-setup-linux-amd64", "Oikela-Setup.exe"})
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
    if check_notes:
        require((kit/"RELEASE-NOTES.md").read_text() == notes(version), "Unreviewed notes")
    hashes["SHA256SUMS"] = digest(kit/"SHA256SUMS")
    return hashes


def household_changes(text):
    section = text.partition("\n### For households\n")[2]
    lines = section.split("\n#", 1)[0].splitlines()
    return [line for line in lines if line.startswith("- ") and line[2:].strip()]


def notes(version):
    require(PATTERN.fullmatch("v"+version), "Invalid version")
    template = (ROOT/".github/alpha.md").read_text(encoding="utf-8").strip()
    require(template.count("@CHANGES@") == 1 and "@VERSION@" in template,
            "Missing version or household changes in release notes")
    current = household_changes((ROOT/"CHANGELOG.md").read_text(encoding="utf-8"))
    base = os.getenv("NOTES_BASE")
    if base:
        require(re.fullmatch("[0-9a-f]{40}", base), "Invalid release notes base")
        previous = subprocess.check_output(["git", "show", base+":CHANGELOG.md"], cwd=ROOT)
        already_shipped = set(household_changes(previous.decode("utf-8")))
        current = [line for line in current if line not in already_shipped]
    require(current, "Add a new household release note to CHANGELOG.md before shipping")
    return template.replace("@VERSION@", version).replace("@CHANGES@", "\n".join(current))


class TransientUpload(Exception):
    pass


def upload_missing(rid, path, checked, hashes, tag):
    # An interrupted POST may have succeeded. Inspect before sending any more bytes.
    for attempt in range(3):
        try:
            upload(rid, path)
            return
        except (ConnectionError, TimeoutError, http.client.IncompleteRead, TransientUpload):
            time.sleep(2 ** attempt)
            release = checked()
            require(release["draft"], "Draft changed during upload")
            seen = validate_assets(release, hashes, partial=True)
            if path.name in seen:
                return
            if attempt == 2 or api("git/ref/heads/main")["object"]["sha"] != SHA:
                record_interruption(release)
                raise SystemExit("Upload interrupted. Attempts exhausted or main moved") from None
            guard()
            require(not any(r["ref"] == "refs/tags/"+tag for r in api("git/matching-refs/tags/"+tag)),
                    "Tag collision")


def upload(rid, path):
    # Fixed HTTPS host. Do not follow upload redirects or log request headers.
    conn = http.client.HTTPSConnection("uploads.github.com", timeout=240)
    try:
        conn.request("POST", f"/repos/{REPO}/releases/{int(rid)}/assets?name={quote(path.name)}",
                     path.read_bytes(), {"Authorization": "Bearer "+os.environ["GH_TOKEN"],
                                         "Content-Type": "application/octet-stream"})
        response = conn.getresponse()
        if response.status in (408, 500, 502, 503, 504):
            raise TransientUpload()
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
    require(not PUBLICATION_PAUSED, "Public alpha publication is paused")
    base = os.getenv("NOTES_BASE")
    receipts = []
    require(base and decision(receipts) == ("build", version, base), "Plan changed since qualification")
    tag = "v"+version
    hashes = inspect(kit, version, SHA)
    require(hashes["SHA256SUMS"] == expected, "Artifact changed since qualification")
    releases = [r for r in pages("releases") if r["tag_name"] == tag]
    require(len(releases) <= 1, "Ambiguous release")
    owner = RUN
    if releases:
        marker = re.match(r"<!-- oikela-run ([0-9]+) -->", releases[0]["body"] or "")
        require(marker, "Unrecognized draft")
        owner = marker[1]
    body = (f"<!-- oikela-run {owner} -->\n{notes(version)}\n\nCommit `{SHA}`\n\n"
            f"SHA256SUMS `{expected}`\n\n[Delivery checks](https://github.com/{REPO}/actions/runs/{owner}) · [Installation](https://github.com/{REPO}/blob/{SHA}/docs/prerelease.md)")
    if receipts:
        body += "\n\n" + "\n".join(receipts)
    ref = [r for r in api("git/matching-refs/tags/"+tag) if r["ref"] == "refs/tags/"+tag]
    if not releases:
        require(not ref, "Existing tag. Never reuse it")
        guard()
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
            require(public_alpha(), "Public alpha disabled or repository changed")
            upload_missing(release["id"], kit/name, checked, hashes, tag)
        release = checked()
        require(release["draft"], "Draft changed")
        validate_assets(release, hashes)
        if api("git/ref/heads/main")["object"]["sha"] != SHA:
            record_interruption(release)
            raise SystemExit("Main advanced during publication")
        current = []
        require(decision(current) == ("build", version, base) and current == receipts, "Allocation changed")
        require(not any(r["ref"] == "refs/tags/"+tag for r in api("git/matching-refs/tags/"+tag)),
                "Tag collision")
        # GitHub creates the permanent tag at the exact commit on publication.
        api(path, "PATCH", draft=False, prerelease=True, make_latest="false")
    release = checked()
    require(not release["draft"] and release["published_at"] and release["immutable"], "Publication incomplete")
    require(api("git/ref/tags/"+tag)["object"]["sha"] == SHA, "Wrong tag target")
    validate_assets(release, hashes)
    print("Published", release["html_url"], SHA, expected, flush=True)


def retrieve(version, expected):
    require(PATTERN.fullmatch("v"+version), "Invalid retrieval version")
    tag = "v"+version
    release = api("releases/tags/"+tag)
    sha = release["target_commitish"]
    manifest = re.search(r"SHA256SUMS `([0-9a-f]{64})`", release["body"])
    require(manifest and release["immutable"] and release["prerelease"] and not release["draft"] and release["published_at"]
            and release["tag_name"] == tag and release["name"] == tag and
            api("git/ref/tags/"+tag)["object"]["sha"] == sha, "Unexpected release")
    # Fresh delivery is pinned independently by the build job. A read-only
    # retry uses the original release record and its permanent tag.
    if expected != "retry":
        require(sha == SHA and manifest[1] == expected, "Qualification identity changed")
    with tempfile.TemporaryDirectory() as dest:
        subprocess.run(["gh", "release", "download", tag, "--repo", "github.com/"+REPO, "--dir", dest], check=True)
        hashes = inspect(Path(dest), version, sha, check_notes=False,
                         legacy=version in ("0.3.0-rc.1", "0.4.0-alpha.1"))
        require(hashes["SHA256SUMS"] == manifest[1], "Published bytes differ")
        validate_assets(release, hashes)
    print("Verified", release["html_url"], sha, manifest[1])


if __name__ == "__main__":
    match sys.argv[1:]:
        case ["plan"]:
            plan()
        case ["retrieve", version, expected]:
            retrieve(version, expected)
        case ["notes", version]:
            print(notes(version))
        case ["check", kit, version]:
            print(inspect(Path(kit), version, subprocess.check_output(["git","rev-parse","HEAD"], text=True).strip())["SHA256SUMS"])
        case ["publish", kit, version, expected]:
            publish(Path(kit), version, expected)
        case _:
            raise SystemExit("Expected plan, retrieve, notes, check or publish")
