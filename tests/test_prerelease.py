import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]


def script(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / ".github/scripts" / (name+".py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


rc = script("prerelease")


class Policy(unittest.TestCase):
    def test_allocation_and_retry(self):
        self.assertEqual(rc.allocate(["v0.3.0-rc.1"], []), "v0.4.0-alpha.1")
        tag = "v0.4.0-alpha.10"
        draft = dict(tag_name=tag, draft=True, target_commitish="a"*40)
        with patch.object(rc, "SHA", "a"*40):
            self.assertEqual(rc.allocate(["v0.4.0-alpha.9"], [draft]), tag)
            self.assertEqual(rc.allocate([tag], []), "v0.4.0-alpha.11")
            for tags in ([tag], ["v0.4.0"], ["v0.4.0-rc.1"], ["v0.4.0-alpha.11"]):
                with self.assertRaises(SystemExit):
                    rc.allocate(tags, [draft])
            with self.assertRaises(SystemExit):
                rc.allocate([], [dict(draft, target_commitish="b"*40)])
        with self.assertRaises(SystemExit):
            rc.notes("0.4.0")

    def test_reserved_draft(self):
        previous = ["v0.4.0-alpha.2"]
        self.assertEqual(rc.allocate(previous, []), "v0.4.0-alpha.4")
        old = dict(tag_name=rc.RESERVED, draft=True, prerelease=True, id=480250566,
                   target_commitish="c4d99a41b24275d1fa109405b5ce77ac5a8261c0", assets=[], body="")
        for tags, releases in ((previous, [old]), ([rc.RESERVED], []), ([], [old, old])):
            with self.assertRaises(SystemExit):
                rc.allocate(tags, releases)
        with patch.object(rc, "draft_fingerprint", return_value=
                          "72bd839d8e21f30d17d638630b08310e2250436e88f83647846833a8c439d273"):
            self.assertEqual(rc.allocate(previous, [old]), "v0.4.0-alpha.4")
            with self.assertRaises(SystemExit):
                rc.allocate(previous, [old, dict(old, tag_name="v0.4.0-alpha.4", target_commitish="wrong")])

    def test_alpha13_recovery(self):
        tags = ["v0.4.0-alpha.12"]
        tag = "v0.4.0-alpha.14"
        old = dict(tag_name=rc.INTERRUPTED, draft=True, prerelease=True, id=490583773,
                   target_commitish="2b4076cef4d2050b68a72764d00ca428381191b0", assets=[], body="")
        self.assertEqual(rc.allocate(tags, []), tag)
        with self.assertRaises(SystemExit):
            rc.allocate(tags, [old])
        with patch.object(rc, "draft_fingerprint", return_value=
                          "f43d3445a5e3bae8f7b1790f931382a40dfdacb5c9e8a0ef84f3daf73579c742"):
            self.assertEqual(rc.allocate(tags, [old]), tag)
            self.assertEqual(rc.allocate(tags+[tag], [old]), "v0.4.0-alpha.15")
            for refs, releases in ((tags+[rc.INTERRUPTED], []), (tags, [old, old]),
                                   (tags, [dict(old, id=1)]), (tags, [dict(old, draft=False)]),
                                   (tags, [dict(old, target_commitish="b"*40)]),
                                   (tags, [old, dict(old, tag_name=tag)])):
                with self.assertRaises(SystemExit):
                    rc.allocate(refs, releases)

    def test_recovery_push_only(self):
        last = dict(tag_name="v0.4.0-alpha.12", target_commitish="a"*40, draft=False,
                    published_at="today", prerelease=True, immutable=True)
        with (patch.object(rc, "guard"), patch.object(rc, "verified", return_value=True),
              patch.object(rc, "pages", side_effect=lambda p: [last] if p == "releases" else []),
              patch.object(rc, "api", return_value={"object": {"sha": "a"*40}, "artifacts": []}),
              patch.object(rc, "changes", return_value=["docs/releases.md"]) as diff,
              patch.dict(os.environ, GITHUB_EVENT_NAME="push", BEFORE="b"*40)):
            self.assertEqual(rc.decision(), ("build", "0.4.0-alpha.14", "a"*40))
            diff.side_effect = [["docs/releases.md"], []]
            self.assertEqual(rc.decision()[0], "test")
            diff.side_effect = None
            last["tag_name"] = "v0.4.0-alpha.14"
            self.assertEqual(rc.decision()[0], "test")

    def test_main_only_and_disabled_by_default(self):
        with patch.object(rc, "PUBLICATION_PAUSED", False), patch.dict(os.environ, GITHUB_REPOSITORY=rc.REPO, GITHUB_EVENT_NAME="push",
                        GITHUB_REF="refs/heads/main", OIKELA_PUBLIC_ALPHA=""), patch.object(rc, "RUN", "1"), patch.object(
                            rc, "SHA", "a"*40), patch.object(rc, "api", return_value={"visibility":"public"}):
            with self.assertRaisesRegex(SystemExit, "disabled"):
                rc.guard()
            os.environ["GITHUB_REF"] = "refs/heads/other"
            with self.assertRaisesRegex(SystemExit, "integrated"):
                rc.guard()

    def test_reconcile(self):
        item = {"name": "one", "state": "uploaded", "digest": "sha256:x"}
        release = {"assets": [item]}
        hashes = {"one":"x", "two":"y"}
        self.assertEqual(rc.validate_assets(release, hashes, True), {"one"})
        with self.assertRaises(SystemExit):
            rc.validate_assets(release, hashes)
        for change in ({"name":"extra"}, {"state":"starter"}, {"digest":"sha256:z"}, {}):
            with self.assertRaises(SystemExit):
                rc.validate_assets({"assets":[item, dict(item, **change)]}, hashes, True)

    def test_credentials(self):
        scan = script("scan")
        for data in (b"ghp_"+b"a"*36, b"-----BEGIN "+b"OPENSSH PRIVATE KEY-----"):
            with self.assertRaises(SystemExit):
                scan.check("fixture", data)

    def test_selector(self):
        with tempfile.TemporaryDirectory() as temp:
            work = Path(temp)
            gh = work/"gh"
            gh.write_text(r"""#!/bin/bash
case "${!#}" in
*/releases/latest) cat latest ;;
*/releases\?*page=1) cat first ;;
*/releases\?*) cat list ;;
*/releases/tags/*) cat exact ;;
*/assets/1) cat launcher ;;
*/assets/2) cat archive ;;
*) exit 1 ;;
esac
""")
            gh.chmod(0o700)
            launcher = b'test -z "$GH_TOKEN" && test "$1" = --archive && test "$3" = --verify-only && touch ran'
            (work/"launcher").write_bytes(launcher)
            (work/"archive").write_bytes(b"kit")

            def release(tag, pre):
                return dict(tag_name=tag, published_at="today", draft=False, prerelease=pre,
                            assets=[dict(name=name, id=i, state="uploaded",
                                         digest="sha256:"+hashlib.sha256(payload).hexdigest())
                                    for i, (name, payload) in enumerate([
                                        ("get-oikela.sh", launcher),
                                        ("oikela-"+tag[1:]+"-linux-amd64.tar.gz", b"kit")], 1)])

            def run(*args):
                result = subprocess.run(["bash", ROOT/"bootstrap/select.sh", *args], cwd=work,
                                        env=dict(os.environ, PATH=temp+":"+os.environ["PATH"],
                                                 GH_TOKEN="fixture", OIKELA_PUBLIC="0"), capture_output=True)
                return result.returncode

            new = release("v0.4.0-alpha.10", True)
            (work/"first").write_text(json.dumps([release("v0.4.0-alpha.9", True)] * 100))
            (work/"list").write_text(json.dumps([new, dict(new, draft=True, tag_name="v0.4.0-alpha.11"),
                release("v0.4.0-alpha.012", True), release("v0.5.0-rc.1", True)]))

            (work/"exact").write_text(json.dumps(new))
            (work/"latest").write_text(json.dumps(new))
            self.assertNotEqual(run(), 0)
            self.assertNotEqual(run("v0.3.0-rc.01"), 0)
            self.assertFalse((work/"ran").exists())
            for selection in ("prerelease", new["tag_name"]):
                self.assertEqual(run(selection, "--verify-only"), 0)
                (work/"ran").unlink()
            (work/"latest").write_text(json.dumps(release("v0.2.0", False)))
            self.assertEqual(run("stable", "--verify-only"), 0)
            (work/"ran").unlink()
            historical = release("v0.3.0-rc.1", True)
            (work/"exact").write_text(json.dumps(historical))
            self.assertEqual(run("v0.3.0-rc.1", "--verify-only"), 0)
            (work/"ran").unlink()
            (work/"exact").write_text(json.dumps(dict(new, assets=[])))
            self.assertNotEqual(run("prerelease", "--verify-only"), 0)
            (work/"exact").write_text(json.dumps(new))
            (work/"archive").write_bytes(b"damaged")
            self.assertNotEqual(run("prerelease", "--verify-only"), 0)
            self.assertFalse((work/"ran").exists())

    def test_cumulative_inputs_and_clock(self):
        for path in ("bootstrap/select.sh", "internal/resident/http.go", "cmd/oikela/main.go",
                     "brand/dist/logos/horizontal-color.svg"):
            self.assertTrue(rc.eligible([path], "push"))
        for path in ("docs/licensing.md", "LICENSE", "go.mod", "go.sum", "bootstrap/README.md"):
            self.assertFalse(rc.eligible([path], "push"))
            self.assertTrue(rc.eligible([path], "schedule"))
            self.assertTrue(rc.eligible([path], "workflow_dispatch"))
        for event in ("schedule", "push", "workflow_dispatch"):
            self.assertFalse(rc.eligible([], event))
        for month, hour in [(1, 10), (7, 9)]:
            delayed = rc.datetime(2026, month, 10, 5, tzinfo=rc.ZoneInfo("America/Denver"))
            self.assertEqual([h for h in (9, 10) if rc.scheduled(f"17 {h} * * *", delayed)], [hour])

    def test_planner(self):
        historical = dict(tag_name="v0.3.0-rc.1", target_commitish="a"*40,
                          draft=False, published_at="today", prerelease=True, immutable=True)
        releases = [historical]
        with patch.object(rc, "guard"), patch.object(rc, "pages", side_effect=lambda p: (
                releases if p == "releases" else [])), patch.object(rc, "verified", return_value=True) as done, \
                patch.object(rc, "api", return_value={"object": {"sha": "a"*40}, "artifacts": []}), \
                patch.object(rc, "changes", return_value=["go.sum"]) as diff, \
                patch.dict(os.environ, GITHUB_EVENT_NAME="push"):
            self.assertEqual(rc.decision(), ("test", "0.4.0-alpha.1", ""))
            with patch.dict(os.environ, BEFORE="b"*40):
                diff.side_effect = [["bootstrap/select.sh"], []]
                self.assertEqual(rc.decision(), ("test", "0.4.0-alpha.1", ""))
                diff.side_effect = None
            os.environ["GITHUB_EVENT_NAME"] = "schedule"
            self.assertEqual(rc.decision(), ("build", "0.4.0-alpha.1", "a"*40))
            diff.assert_called_with("a"*40)
            releases.append(dict(historical, tag_name="v0.4.0-alpha.1"))
            done.return_value = False
            self.assertEqual(rc.decision(), ("retry", "0.4.0-alpha.1", ""))
            done.return_value = True
            diff.return_value = []
            for event in ("schedule", "push", "workflow_dispatch"):
                os.environ["GITHUB_EVENT_NAME"] = event
                self.assertEqual(rc.decision(), ("test", "0.4.0-alpha.1", "") if event == "push" else ("skip", "", ""))

    def test_success_without_both_downloads_is_not_a_receipt(self):
        release = dict(tag_name="v0.4.0-alpha.1", body="<!-- oikela-run 123 -->",
                       target_commitish="a"*40, published_at="today")
        run = dict(head_sha="a"*40, head_branch="main", path=".github/workflows/candidate.yml",
                   conclusion="success")
        for result in ("skipped", "failure", "success"):
            jobs = {"jobs": [dict(name="Delivered v0.4.0-alpha.1", conclusion=result)]}
            with patch.object(rc, "api", side_effect=[run, jobs, {"workflow_runs": []}]):
                self.assertEqual(rc.verified(release), result == "success")

    def test_no_external_authority(self):
        with patch.dict(os.environ, GITHUB_REPOSITORY="fork/oikela", GITHUB_EVENT_NAME="push",
                        GITHUB_REF="refs/heads/main"), patch.object(rc, "api") as api:
            with self.assertRaises(SystemExit):
                rc.guard()
            os.environ.update(GITHUB_REPOSITORY=rc.REPO, GITHUB_EVENT_NAME="pull_request")
            with self.assertRaises(SystemExit):
                rc.guard()
            api.assert_not_called()

    def test_retry_after_disconnect(self):
        release = dict(draft=True, assets=[])
        asset = dict(name="kit", state="uploaded", digest="sha256:expected")
        with (patch.object(rc, "upload") as send, patch.object(rc.time, "sleep") as sleep,
              patch.object(rc, "guard") as guard, patch.object(rc, "api", side_effect=lambda p:
                  {"object": {"sha": rc.SHA}} if p == "git/ref/heads/main" else []),
              patch.object(rc, "record_interruption") as record):
            def attempt():
                rc.upload_missing(17, Path("kit"), lambda: release, {"kit": "expected"}, "v0.4.0-alpha.15")
            send.side_effect = [rc.http.client.RemoteDisconnected(), None]
            attempt()
            self.assertEqual(send.call_count, 2)
            guard.assert_called_once()
            send.reset_mock()
            release["assets"] = [asset]
            send.side_effect = TimeoutError()
            attempt()
            send.assert_called_once()
            for invalid in (dict(asset, digest="bad"), dict(asset, state="starter")):
                release["assets"] = [invalid]
                with self.assertRaisesRegex(SystemExit, "altered asset"):
                    attempt()
            record.assert_not_called()
            release["assets"] = []
            send.reset_mock()
            sleep.reset_mock()
            send.side_effect = rc.TransientUpload()
            with self.assertRaisesRegex(SystemExit, "Attempts exhausted"):
                attempt()
            self.assertEqual(send.call_count, 3)
            self.assertEqual([c.args[0] for c in sleep.call_args_list], [1, 2, 4])
            record.assert_called_once_with(release)

    def test_superseded_upload(self):
        tag = "v0.4.0-alpha.15"
        last = dict(tag_name="v0.4.0-alpha.14", draft=False, immutable=True, created_at="earlier")
        draft = dict(id=7, name=tag, tag_name=tag, draft=True, prerelease=True, target_commitish="a"*40,
                     author={"id": 371574101}, assets=[], body="original")
        source = dict(id=123, head_sha="a"*40, head_branch="main", head_repository_id=rc.REPO_ID)
        run = dict(source, path=".github/workflows/candidate.yml", event="push", conclusion="failure")
        step = dict(name="Save interrupted upload receipt", conclusion="success")
        job = dict(name="publish", conclusion="failure", steps=[step])
        with (tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, GITHUB_OUTPUT=tmp+"/out"),
              patch.object(rc, "SHA", "b"*40), patch.object(rc, "api") as api):
            with patch.object(rc, "SHA", "a"*40):
                with self.assertRaises(SystemExit):
                    rc.record_interruption(dict(draft, author={"id": 42}))
                rc.record_interruption(draft)
            name = Path(tmp, "out").read_text().strip().removeprefix("receipt=")
            evidence = dict(name=name, expired=False, workflow_run=source)
            replies = {"actions/artifacts?per_page=100": {"artifacts": [evidence]},
                       "actions/runs/123": run, "actions/runs/123/jobs": {"jobs": [job]}}
            api.side_effect = replies.__getitem__
            for publisher in (True, False):
                rows = [last, draft] if publisher else [last]
                pins, pending = rc.interrupted(last, rows, [], publisher)
                self.assertEqual(rc.allocate([], rows, pins), "v0.4.0-alpha.16")
                self.assertEqual(pending, ["<!-- "+name+" -->"])
            for rows, tags in (([], []), ([draft], [tag]), ([dict(draft, body="changed")], [])):
                with self.assertRaises(SystemExit):
                    rc.interrupted(last, rows, tags, True)
            for obj, change in ((run, {"event": "pull_request"}), (source, {"head_repository_id": 1}),
                                (step, {"conclusion": "failure"}), (evidence, {"expired": True})):
                with patch.dict(obj, change):
                    pins, _ = rc.interrupted(last, [draft], [], True)
                    with self.assertRaises(SystemExit):
                        rc.allocate([], [draft], pins)
            with patch.object(rc, "SHA", "a"*40):
                pins, _ = rc.interrupted(last, [draft], [], True)
                self.assertEqual(rc.allocate([], [draft], pins), tag)
            evidence["expired"] = True
            successor = dict(last, tag_name="v0.4.0-alpha.16", body=pending[0])
            pins, new = rc.interrupted(successor, [successor, draft], [], True)
            self.assertEqual(new, [])
            self.assertIn(tag, pins)
            with self.assertRaises(SystemExit):
                rc.interrupted(successor, [successor, dict(draft, id=8)], [], True)

    def test_interrupted_upload_and_duplicate(self):
        version = "0.4.0-alpha.1"
        tag = "v"+version
        sha = "a"*40
        state = []
        writes = []

        def api(path, method="GET", **fields):
            if method == "POST":
                writes.append(fields)
                state.append(dict(fields, id=1, assets=[], html_url="fixture"))
            if method == "PATCH":
                writes.append(fields)
                state[0].update(fields, published_at="today", immutable=True)
            if path.startswith("git/matching-refs"):
                return []
            if path.startswith("git/ref/"):
                return {"object": {"sha": sha}}
            if not path:
                return {"visibility": "private"}
            return state[0]

        def upload(rid, path):
            if path.name == "kit" and len(state[0]["assets"]) == 1 and rc.RUN == "1":
                raise RuntimeError("interrupted")
            state[0]["assets"].append(dict(name=path.name, digest="sha256:hash", state="uploaded"))

        with patch.object(rc, "PUBLICATION_PAUSED", False), patch.object(rc, "api", side_effect=api), patch.object(rc, "guard"), \
                patch.object(rc, "public_alpha", return_value=True), patch.dict(os.environ, NOTES_BASE=sha), \
                patch.object(rc, "decision", return_value=("build", version, sha)) as plan, \
                patch.object(rc, "pages", return_value=state), patch.object(rc, "SHA", sha), \
                patch.object(rc, "RUN", "1"), patch.object(rc, "upload", side_effect=upload), \
                patch.object(rc, "notes", return_value="Original notes"), \
                patch.object(rc, "inspect", return_value={"SHA256SUMS":"hash", "kit":"hash"}):
            with patch.dict(os.environ, NOTES_BASE="b"*40), self.assertRaisesRegex(SystemExit, "Plan changed"):
                rc.publish(ROOT, version, "hash")
            with self.assertRaises(SystemExit):
                rc.publish(ROOT, version, "wrong")
            self.assertEqual(writes, [])
            with self.assertRaises(RuntimeError):
                rc.publish(ROOT, version, "hash")
            self.assertTrue(state[0]["draft"])
            rc.RUN = "2"
            with self.assertRaises(SystemExit):
                with patch.object(rc, "notes", return_value="changed"):
                    rc.publish(ROOT, version, "hash")
            rc.publish(ROOT, version, "hash")
            self.assertFalse(state[0]["draft"])
            self.assertEqual(state[0]["tag_name"], tag)
            plan.return_value = ("skip", "", "")
            with self.assertRaises(SystemExit):
                rc.publish(ROOT, version, "hash")
            self.assertEqual(len(writes), 2)
            self.assertTrue(all(w["prerelease"] and w["make_latest"] == "false" for w in writes))

    def test_public_qualification_and_failed_gates(self):
        with tempfile.TemporaryDirectory() as work, patch.dict(os.environ, GITHUB_EVENT_NAME="push",
                GITHUB_REPOSITORY=rc.REPO, GITHUB_OUTPUT=work+"/out", OIKELA_PUBLIC_ALPHA=""), \
                patch.object(rc, "api", return_value={"visibility":"public"}):
            rc.plan()
            self.assertIn("mode=test", Path(work, "out").read_text())
        workflow = (ROOT/".github/workflows/candidate.yml").read_text()
        self.assertIn("needs: [source, plan, qualify, windows, workstation]", workflow)
        self.assertIn("cancel-in-progress: ${{ github.event_name == 'pull_request' }}", workflow)
        self.assertNotIn("\n      contents: write", workflow)
        self.assertEqual(workflow.count("permission-contents: write"), 1)
        self.assertEqual(workflow.count("secrets.ALPHA_APP_PRIVATE_KEY"), 1)
        publisher = workflow.split("\n  publish:\n")[1].split("\n  retrieve:\n")[0]
        self.assertIn("false && needs.plan.outputs.mode == 'build'", publisher)
        for gate in ("environment: public-alpha", "github.ref == 'refs/heads/main'",
                     "github.repository_id == '1473505382'", "github.event.repository.visibility == 'public'",
                     "vars.OIKELA_PUBLIC_ALPHA == 'v0.4.0-alpha'", "secrets.ALPHA_APP_PRIVATE_KEY",
                     "GH_TOKEN: ${{ steps.publisher.outputs.token }}"):
            self.assertIn(gate, publisher)
        self.assertIn("OIKELA_PUBLIC=1 bash bootstrap/select.sh", workflow)
        self.assertIn("select.ps1 -Public", workflow)
        self.assertIn("needs.delivered.result != 'success'", workflow)

    def test_owner_pause_keeps_main_qualification_and_denies_publication(self):
        self.assertTrue(rc.PUBLICATION_PAUSED)
        repo = dict(full_name=rc.REPO, id=rc.REPO_ID, visibility="public", default_branch="main")
        for event in ("push", "workflow_dispatch", "schedule"):
            with (self.subTest(event=event), tempfile.TemporaryDirectory() as work,
                  patch.dict(os.environ, GITHUB_EVENT_NAME=event, GITHUB_REPOSITORY=rc.REPO,
                             GITHUB_REF="refs/heads/main", OIKELA_PUBLIC_ALPHA="v0.4.0-alpha",
                             GITHUB_OUTPUT=work+"/out", CRON="17 9 * * *"),
                  patch.object(rc, "scheduled", return_value=True),
                  patch.object(rc, "api", return_value=repo) as api,
                  patch.object(rc, "decision") as decision):
                rc.plan()
                self.assertEqual(Path(work, "out").read_text().splitlines(),
                                 ["mode=test", "version=0.4.0-alpha.1"])
                decision.assert_not_called()
                api.assert_called_once_with("")
                api.reset_mock()
                with self.assertRaisesRegex(SystemExit, "publication is paused"):
                    rc.guard()
                with self.assertRaisesRegex(SystemExit, "publication is paused"):
                    rc.publish(Path(work), "0.4.0-alpha.99", "fixture")
                api.assert_not_called()

    def test_public_alpha_requires_explicit_line_and_exact_repository(self):
        repo = dict(full_name=rc.REPO, id=rc.REPO_ID, visibility="public", default_branch="main")
        line = "v0.4.0-alpha"
        for event, name, ref, switch, metadata, allowed in [
                ("push", rc.REPO, "main", line, repo, True),
                ("workflow_dispatch", rc.REPO, "main", line, repo, True),
                ("schedule", rc.REPO, "main", line, repo, True),
                ("push", rc.REPO, "main", "", repo, False),
                ("push", rc.REPO, "main", "v0.4.0", repo, False),
                ("push", rc.REPO, "main", line, dict(repo, visibility="private"), False),
                ("push", rc.REPO, "main", line, dict(repo, id=1), False),
                ("push", rc.REPO, "main", line, dict(repo, default_branch="other"), False),
                ("push", rc.REPO, "main", line, dict(repo, full_name="other/oikela"), False),
                ("workflow_dispatch", rc.REPO, "other", line, repo, False),
                ("pull_request", rc.REPO, "main", line, repo, False),
                ("pull_request_target", rc.REPO, "main", line, repo, False),
                ("push", "fixture/fork", "main", line, repo, False)]:
            with (self.subTest(event=event, name=name, ref=ref, switch=switch, metadata=metadata),
                    tempfile.TemporaryDirectory() as work,
                    patch.dict(os.environ, GITHUB_EVENT_NAME=event, GITHUB_REPOSITORY=name,
                               GITHUB_REF="refs/heads/"+ref, OIKELA_PUBLIC_ALPHA=switch,
                               GITHUB_OUTPUT=work+"/out", CRON="test"),
                    patch.object(rc, "PUBLICATION_PAUSED", False),
                    patch.object(rc, "scheduled", return_value=True),
                    patch.object(rc, "decision", return_value=("build", "0.4.0-alpha.5", "a"*40)) as decision,
                    patch.object(rc, "api", return_value=metadata)):
                rc.plan()
                self.assertEqual(decision.call_count, int(allowed))
                self.assertEqual(Path(work, "out").read_text().splitlines(),
                                 ["notes_base="+"a"*40, "mode=build", "version=0.4.0-alpha.5"] if allowed else
                                 ["mode=test", "version=0.4.0-alpha.1"])

    def test_guard_requires_current_merged_revision(self):
        sha = "a"*40
        repo = dict(full_name=rc.REPO, id=rc.REPO_ID, visibility="public", default_branch="main")
        with (patch.dict(os.environ, GITHUB_EVENT_NAME="push", GITHUB_REPOSITORY=rc.REPO,
                         GITHUB_REF="refs/heads/main", OIKELA_PUBLIC_ALPHA="v0.4.0-alpha"),
              patch.object(rc, "PUBLICATION_PAUSED", False),
              patch.object(rc, "SHA", sha), patch.object(rc, "RUN", "42"),
              patch.object(rc, "api") as api, patch.object(rc, "pages") as prs):
            api.side_effect = [repo, {"object": {"sha": "b"*40}}]
            with self.assertRaisesRegex(SystemExit, "Main changed"):
                rc.guard()
            prs.assert_not_called()
            for merged in (False, True):
                api.side_effect = [repo, {"object": {"sha": sha}}]
                prs.return_value = [dict(merged_at=merged, merge_commit_sha=sha, base={"ref":"main"})]
                if merged:
                    rc.guard()
                else:
                    with self.assertRaisesRegex(SystemExit, "merged main PR"):
                        rc.guard()

    def test_setup_executable_verified_before_execution(self):
        verifier = script("verify_setup")
        payload = b"fixture executable"
        name = "Oikela-Setup.exe" if os.name == "nt" else "oikela-setup-linux-amd64"
        release = dict(tag_name="v0.4.0-alpha.2", draft=False, prerelease=True,
                       immutable=True, target_commitish="a"*40, published_at="today", assets=[dict(
                           name=name, state="uploaded", digest="sha256:"+hashlib.sha256(payload).hexdigest())])
        for failure in ("digest mismatch", "different release", None):
            with tempfile.TemporaryDirectory() as temp, patch.dict(os.environ, GH_TOKEN="fixture"):
                dest = Path(temp)/"setup"
                calls = []

                def run(args, **kwargs):
                    calls.append(args)
                    if args[0] == "curl":
                        self.assertTrue(args[-1].endswith("/releases/download/v0.4.0-alpha.2/"+name))
                        (dest/name).write_bytes(b"bad" if failure == "digest mismatch" else payload)
                    else:
                        self.assertNotIn("GH_TOKEN", kwargs["env"])
                        self.assertEqual(args[1:], ["-public", "-channel", "experimental", "-verify-only"])
                        revision = "b"*40 if failure else "a"*40
                        return subprocess.CompletedProcess(args, 0, f"Selected v0.4.0-alpha.2 (commit {revision}).")

                with (patch.object(subprocess, "check_output", return_value=json.dumps(release).encode()),
                      patch.object(subprocess, "run", side_effect=run)):
                    if failure:
                        with self.assertRaisesRegex(SystemExit, failure):
                            verifier.verify("0.4.0-alpha.2", dest)
                    else:
                        verifier.verify("0.4.0-alpha.2", dest)
                    self.assertEqual(len(calls), 1 if failure == "digest mismatch" else 2)

    def test_release_notes_include_only_unshipped_household_changes(self):
        with (tempfile.TemporaryDirectory() as temp, patch.object(rc, "ROOT", Path(temp)),
              patch.dict(os.environ, NOTES_BASE="a"*40),
              patch.object(subprocess, "check_output") as previous):
            (rc.ROOT/".github").mkdir()
            (rc.ROOT/".github/alpha.md").write_text("# v@VERSION@\n@CHANGES@")
            old = "# Changes\n### For households\n- Earlier fix\n### Other changes\n- Internal"
            previous.return_value = old.encode()
            current = rc.ROOT/"CHANGELOG.md"
            current.write_text(old)
            with self.assertRaisesRegex(SystemExit, "new household"):
                rc.notes("0.4.0-alpha.5")
            current.write_text(old.replace("- Earlier", "- New fix\n- Earlier"))
            self.assertEqual(rc.notes("0.4.0-alpha.5"), "# v0.4.0-alpha.5\n- New fix")
            previous.assert_called_with(["git", "show", "a"*40+":CHANGELOG.md"], cwd=rc.ROOT)

    def test_download_bound_to_qualification(self):
        version = "0.4.0-alpha.1"
        sha = "a"*40
        release = dict(immutable=True, target_commitish=sha, tag_name="v"+version, name="v"+version,
                       prerelease=True, draft=False, published_at="today",
                       body="SHA256SUMS `"+"a"*64+"`")
        for expected in ["", "b"*64]:
            with patch.object(rc, "SHA", sha), patch.object(rc, "api", side_effect=[
                    release, {"object": {"sha": sha}}]), patch.object(subprocess, "run") as download:
                with self.assertRaisesRegex(SystemExit, "Qualification identity"):
                    rc.retrieve(version, expected)
                download.assert_not_called()
