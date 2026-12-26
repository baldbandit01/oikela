import hashlib
import gzip
import importlib.util
import io
import json
import tempfile
import unittest
from subprocess import CalledProcessError
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location(
    "image", Path(__file__).parents[1] / "bootstrap/workload-image.py"
)
image = importlib.util.module_from_spec(spec)
spec.loader.exec_module(image)


class ImageTest(unittest.TestCase):
    def test_resolve_vm_alias(self):
        digest = "a" * 128
        responses = {
            image.DEBIAN + "latest/SHA512SUMS": digest + "  debian-13-genericcloud-amd64.qcow2\n",
            image.DEBIAN: '<a href="20261123-2671/">',
            image.DEBIAN + "20261123-2671/SHA512SUMS": digest + "  debian-13-genericcloud-amd64-20261123-2671.qcow2\n",
        }
        with patch.object(image, "metadata", responses.__getitem__):
            result = image.resolve("qemu")
        self.assertEqual(result["image_checksum"], digest)
        self.assertIn("/20261123-2671/", result["image_url"])

    def test_resolve_latest_lxc(self):
        digest = "b" * 128
        catalog = "\n\n".join(
            f"Location: system/debian-13-standard_{version}_amd64.tar.zst\nsha512sum: {digest}"
            for version in ("13.9-1", "13.10-1")
        ).encode()
        responses = {image.APL_INDEX + ".gz": gzip.compress(catalog),
                     image.APL_INDEX + ".asc": b"fixture signature"}
        with patch.object(image, "metadata_bytes", responses.__getitem__), patch.object(image.subprocess, "run") as verify:
            def check_signature(command, **options):
                self.assertEqual(Path(command[-2]).read_bytes(), b"fixture signature")
                self.assertEqual(Path(command[-1]).read_bytes(), catalog)
                self.assertTrue(options["check"])

            verify.side_effect = check_signature
            result = image.resolve("lxc")
            self.assertEqual(image.exact_checksum("lxc", result["image_url"]), digest)
            verify.side_effect = CalledProcessError(1, "sqv")
            with self.assertRaises(CalledProcessError):
                image.resolve("lxc")
        self.assertIn("13.10-1", result["image_url"])
        self.assertEqual(result["image_checksum"], digest)

    def test_stage_verifies_checksum_and_never_overwrites(self):
        content = b"fixture"
        for correct in (False, True):
            digest = hashlib.sha512(content if correct else b"wrong").hexdigest()
            review = {"target": {"kind": "qemu", "image_checksum": digest, "image_url": "https://fixture.invalid/image"}}
            with (tempfile.TemporaryDirectory() as directory,
                  patch.object(image, "open_url", return_value=io.BytesIO(content)),
                  patch.object(image, "exact_checksum", return_value=digest)):
                target = Path(directory) / "image"
                if not correct:
                    with self.assertRaises(ValueError):
                        image.stage(review, target)
                    self.assertEqual(list(Path(directory).iterdir()), [])
                else:
                    image.stage(review, target)
                    self.assertEqual(target.read_bytes(), content)
                    with self.assertRaises(FileExistsError):
                        image.stage(review, target)
                    self.assertEqual(target.read_bytes(), content)
                    image.verify_staged(review, target)
                    target.write_bytes(b"changed")
                    with self.assertRaisesRegex(ValueError, "checksum mismatch"):
                        image.verify_staged(review, target)
                    link = target.with_name("link")
                    link.symlink_to(target)
                    with self.assertRaises(OSError):
                        image.verify_staged(review, link)

    def test_stage_retry_preserves_exact_approval(self):
        content = b"fixture"
        digest = hashlib.sha512(content).hexdigest()
        review = {"target": {"kind": "qemu", "image_checksum": digest,
                             "image_url": "https://fixture.invalid/dated/image"}}
        with (tempfile.TemporaryDirectory() as directory,
              patch.object(image, "exact_checksum", side_effect=["a" * 128, digest, digest]) as exact,
              patch.object(image, "open_url", side_effect=[OSError("interrupted"), io.BytesIO(content)]) as download):
            target = Path(directory) / "image"
            with self.assertRaisesRegex(ValueError, "differs from publisher"):
                image.stage(review, target)
            download.assert_not_called()
            with self.assertRaisesRegex(OSError, "interrupted"):
                image.stage(review, target)
            self.assertEqual(list(Path(directory).iterdir()), [])
            image.stage(review, target)
            image.verify_staged(review, target)
            self.assertEqual(exact.call_count, 3)
            self.assertTrue(all(call.args == ("qemu", review["target"]["image_url"])
                                for call in exact.call_args_list))

    def test_dated_vm_must_be_unique_and_confirmed(self):
        build = "20261123-2671"
        name = f"debian-13-genericcloud-amd64-{build}.qcow2"
        digest = "a" * 128
        alias = digest + "  debian-13-genericcloud-amd64.qcow2\n"
        dated = digest + " *" + name + "\n"
        for latest, manifest in [
            (alias + alias + dated, dated),
            (alias.replace(digest, "bad") + dated, dated),
            (alias.replace(digest, "b" * 128) + dated, dated),
            (dated + dated, dated),
            (dated + dated.replace(build, "20261123-2672"), dated),
            (dated, dated.replace(digest, "b" * 128)),
            (dated, dated + dated),
            (dated, dated + dated.strip() + " extra"),
            (dated.replace("amd64", "arm64"), dated),
        ]:
            responses = {image.DEBIAN + "latest/SHA512SUMS": latest,
                         image.DEBIAN + build + "/SHA512SUMS": manifest}
            with (self.subTest(latest=latest, manifest=manifest),
                  patch.object(image, "metadata", responses.__getitem__),
                  self.assertRaises(ValueError)):
                image.resolve("qemu")
        responses = {image.DEBIAN + "latest/SHA512SUMS": alias + dated,
                     image.DEBIAN + build + "/SHA512SUMS": dated}
        with patch.object(image, "metadata", responses.__getitem__):
            self.assertEqual(image.resolve("qemu"), {
                "image_url": image.DEBIAN + build + "/" + name, "image_checksum": digest})

    def test_alias_fallback_two_builds(self):
        older, newer = "20261123-2671", "20261124-2672"
        digest, other = "a" * 128, "b" * 128
        old_name = f"debian-13-genericcloud-amd64-{older}.qcow2"
        new_name = f"debian-13-genericcloud-amd64-{newer}.qcow2"
        for newest, valid in [
            (other + "  " + new_name + "\n", True),
            ((digest + "  " + new_name + "\n") * 2, False),
            ("bad  " + new_name + "\n", False),
        ]:
            responses = {
                image.DEBIAN + "latest/SHA512SUMS": digest + "  debian-13-genericcloud-amd64.qcow2\n",
                image.DEBIAN: f'<a href="{older}/"><a href="{newer}/">',
                image.DEBIAN + newer + "/SHA512SUMS": newest,
                image.DEBIAN + older + "/SHA512SUMS": digest + "  " + old_name + "\n",
            }
            with self.subTest(newest=newest), patch.object(image, "metadata", responses.__getitem__):
                if valid:
                    self.assertEqual(image.resolve("qemu"), {
                        "image_url": image.DEBIAN + older + "/" + old_name, "image_checksum": digest})
                else:
                    with self.assertRaises(ValueError):
                        image.resolve("qemu")

    def test_alias_fallback_stops_on_unreadable_newer_manifest(self):
        older, newer = "20261123-2671", "20261124-2672"
        digest = "a" * 128
        responses = {
            image.DEBIAN + "latest/SHA512SUMS": digest + "  debian-13-genericcloud-amd64.qcow2\n",
            image.DEBIAN: f'<a href="{older}/"><a href="{newer}/">',
            image.DEBIAN + older + "/SHA512SUMS": digest + f"  debian-13-genericcloud-amd64-{older}.qcow2\n",
        }
        with patch.object(image, "metadata", side_effect=responses.__getitem__) as read:
            with self.assertRaises(KeyError):
                image.resolve("qemu")
        self.assertNotIn(image.DEBIAN + older + "/SHA512SUMS", [call.args[0] for call in read.call_args_list])
        responses[image.DEBIAN + newer + "/SHA512SUMS"] = (
            "b" * 128 + f"  debian-13-genericcloud-amd64-{newer}.qcow2\n")
        with patch.object(image, "metadata", side_effect=responses.__getitem__):
            self.assertEqual(image.resolve("qemu"), {
                "image_url": image.DEBIAN + older + f"/debian-13-genericcloud-amd64-{older}.qcow2",
                "image_checksum": digest})

    def test_alias_fallback_orders_same_day_revisions_numerically(self):
        older, newer = "20261124-9", "20261124-10"
        digest = "a" * 128
        responses = {
            image.DEBIAN + "latest/SHA512SUMS": digest + "  debian-13-genericcloud-amd64.qcow2\n",
            image.DEBIAN: f'<a href="{older}/"><a href="{newer}/">',
            image.DEBIAN + older + "/SHA512SUMS": digest + f"  debian-13-genericcloud-amd64-{older}.qcow2\n",
        }
        with patch.object(image, "metadata", side_effect=responses.__getitem__) as read:
            with self.assertRaises(KeyError):
                image.resolve("qemu")
        self.assertNotIn(image.DEBIAN + older + "/SHA512SUMS", [call.args[0] for call in read.call_args_list])
        responses[image.DEBIAN + newer + "/SHA512SUMS"] = (
            "b" * 128 + f"  debian-13-genericcloud-amd64-{newer}.qcow2\n")
        with patch.object(image, "metadata", side_effect=responses.__getitem__):
            self.assertEqual(image.resolve("qemu"), {
                "image_url": image.DEBIAN + older + f"/debian-13-genericcloud-amd64-{older}.qcow2",
                "image_checksum": digest})

    def test_alias_fallback_refuses_readable_missing_candidate(self):
        older, newer = "20261123-2671", "20261124-2672"
        digest = "a" * 128
        for newest in ("", "b" * 128 + "  unrelated-image.qcow2\n"):
            responses = {
                image.DEBIAN + "latest/SHA512SUMS": digest + "  debian-13-genericcloud-amd64.qcow2\n",
                image.DEBIAN: f'<a href="{older}/"><a href="{newer}/">',
                image.DEBIAN + newer + "/SHA512SUMS": newest,
                image.DEBIAN + older + "/SHA512SUMS": digest + f"  debian-13-genericcloud-amd64-{older}.qcow2\n",
            }
            with self.subTest(newest=newest), patch.object(image, "metadata", side_effect=responses.__getitem__):
                with self.assertRaises(ValueError):
                    image.resolve("qemu")
                responses[image.DEBIAN + newer + "/SHA512SUMS"] = (
                    "b" * 128 + f"  debian-13-genericcloud-amd64-{newer}.qcow2\n")
                self.assertEqual(image.resolve("qemu"), {
                    "image_url": image.DEBIAN + older + f"/debian-13-genericcloud-amd64-{older}.qcow2",
                    "image_checksum": digest})

    def test_alias_fallback_refuses_equivalent_revision_spelling(self):
        responses = {
            image.DEBIAN + "latest/SHA512SUMS": "a" * 128 + "  debian-13-genericcloud-amd64.qcow2\n",
            image.DEBIAN: '<a href="20261124-9/"><a href="20261124-09/">',
            image.DEBIAN + "20261124-9/SHA512SUMS": (
                "a" * 128 + "  debian-13-genericcloud-amd64-20261124-9.qcow2\n"),
            image.DEBIAN + "20261124-09/SHA512SUMS": (
                "a" * 128 + "  debian-13-genericcloud-amd64-20261124-09.qcow2\n"),
        }
        with patch.object(image, "metadata", side_effect=responses.__getitem__) as read:
            with self.assertRaisesRegex(ValueError, "ambiguous Debian build revisions"):
                image.resolve("qemu")
        self.assertEqual([call.args[0] for call in read.call_args_list],
                         [image.DEBIAN + "latest/SHA512SUMS", image.DEBIAN])

    def test_alias_fallback_limits_candidate_search(self):
        digest = "a" * 128
        responses = {
            image.DEBIAN + "latest/SHA512SUMS": digest + "  debian-13-genericcloud-amd64.qcow2\n",
            image.DEBIAN: "".join(f'<a href="20261124-{revision}/">' for revision in range(1, 12)),
        }
        for revision in range(1, 12):
            build = f"20261124-{revision}"
            candidate = digest if revision == 1 else "b" * 128
            responses[image.DEBIAN + build + "/SHA512SUMS"] = (
                candidate + f"  debian-13-genericcloud-amd64-{build}.qcow2\n")
        with patch.object(image, "metadata", side_effect=responses.__getitem__):
            with self.assertRaisesRegex(ValueError, "expected exactly one dated Debian cloud image"):
                image.resolve("qemu")
            tenth = "20261124-2"
            responses[image.DEBIAN + tenth + "/SHA512SUMS"] = (
                digest + f"  debian-13-genericcloud-amd64-{tenth}.qcow2\n")
            self.assertEqual(image.resolve("qemu"), {
                "image_url": image.DEBIAN + tenth + f"/debian-13-genericcloud-amd64-{tenth}.qcow2",
                "image_checksum": digest})

    def test_interrupted_stream_then_offline_resume(self):
        data = b"complete image"
        digest = hashlib.sha512(data).hexdigest()
        volume = "staging:import/image"
        review = {"approval_sha256": "approved", "image_volume": volume,
                  "target": {"node": "fixture", "image_storage": "staging", "kind": "qemu",
                             "image_checksum": digest, "image_url": "https://fixture.invalid/dated/image"}}

        class Interrupted(io.BytesIO):
            def read(self, size):
                if self.tell():
                    raise InterruptedError
                return super().read(2)

        with tempfile.TemporaryDirectory() as directory:
            target = Path(directory) / "image"
            with (patch.object(image, "exact_checksum", return_value=digest),
                  patch.object(image, "open_url", side_effect=[Interrupted(data), io.BytesIO(data)])):
                with self.assertRaises(InterruptedError):
                    image.stage(review, target)
                self.assertEqual(list(target.parent.iterdir()), [])
                image.stage(review, target)
            args = ["stage", "--binary", "fixture", "--plan", "plan", "--approve", "approved",
                    "--resume-staged"]
            results = [json.dumps(review), '{"active":1,"content":"import"}', str(target)]
            with (patch("sys.argv", args), patch.object(image, "open_url", side_effect=AssertionError),
                  patch.object(image.subprocess, "check_output", side_effect=results * 2)):
                image.main()
                target.write_bytes(b"changed")
                with self.assertRaisesRegex(ValueError, "checksum mismatch"):
                    image.main()
                self.assertEqual(target.read_bytes(), b"changed")
