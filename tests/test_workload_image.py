import hashlib
import gzip
import importlib.util
import io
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
