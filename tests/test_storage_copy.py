"""#95 pre-switch experiment. Two ordinary temporary directories, no mounts."""
from hashlib import sha256
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest


# Model a workstation-independent copy worker. Interruption points include
# a torn file and a write whose successful reply never reached the caller.
WORKER = """
import os
from pathlib import Path
import sys
root = Path.cwd()
for name in sorted((root / 'source').iterdir()):
    data = name.read_bytes()
    with (root / 'candidate' / name.name).open('xb') as dest:
        if sys.argv[1] == 'partial':
            dest.write(data[:len(data)//2])
            dest.flush()
            os._exit(75)
        dest.write(data)
        dest.flush()
        os.fsync(dest.fileno())
    if sys.argv[1] == 'first':
        os._exit(75)
    if sys.argv[1] == 'pause' and name.name == 'a.pgm':
        (root / 'paused').touch()
        sys.stdin.readline()
if sys.argv[1] == 'reply':
    os._exit(75)
"""


def identity(directory):
    stat = directory.lstat()
    return stat.st_dev, stat.st_ino


def inventory(directory):
    result = {}
    for path in directory.iterdir():
        if path.is_symlink() or not path.is_file() or path.stat().st_nlink != 1:
            raise ValueError("unreviewed entry")
        result[path.name] = sha256(path.read_bytes()).digest()
    return result


class StorageCopy(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.source = self.root / "source"
        self.candidate = self.root / "candidate"
        self.source.mkdir()
        self.candidate.mkdir()
        self.photo = self.source / "a.pgm"
        self.photo.write_bytes(b"P5\n2 2\n255\n" + bytes(range(4)))
        (self.source / "grants").write_bytes(b"reader=yes")
        (self.source / "ownership").write_bytes(b"owner=one")
        self.approved = (identity(self.source), identity(self.candidate))
        self.reviewed = inventory(self.source)

    def copy(self, stop="none"):
        result = subprocess.run([sys.executable, "-I", "-c", WORKER, stop],
                                cwd=self.root, timeout=10)
        self.assertEqual(result.returncode, 0 if stop == "none" else 75)

    def inspect(self):
        # Quiescent comparison only. No promotion, deletion or writer change.
        if self.approved != (identity(self.source), identity(self.candidate)):
            return "path changed"
        try:
            current = inventory(self.source)
            copied = inventory(self.candidate)
        except ValueError:
            return "unknown entry"
        if current != self.reviewed:
            return "source changed"
        if not copied:
            return "empty"
        if copied != self.reviewed:
            return "review candidate"
        return "bytes match"

    def test_cancel_before_copy(self):
        self.assertEqual(self.inspect(), "empty")
        self.assertEqual(inventory(self.source), self.reviewed)

    def test_partial_item_survives_for_review(self):
        self.copy("partial")
        self.assertEqual(self.inspect(), "review candidate")
        self.assertEqual(inventory(self.source), self.reviewed)
        self.assertLess((self.candidate / self.photo.name).stat().st_size, self.photo.stat().st_size)

    def test_interrupted_set(self):
        self.copy("first")
        self.assertEqual(self.inspect(), "review candidate")
        self.assertEqual(inventory(self.source), self.reviewed)

    def test_lost_reply_requires_readback(self):
        self.copy("reply")
        before = inventory(self.candidate)
        for _ in range(2):
            self.assertEqual(self.inspect(), "bytes match")
        self.assertEqual(inventory(self.candidate), before)

    def test_late_addition_needs_another_pass(self):
        with subprocess.Popen([sys.executable, "-I", "-c", WORKER, "pause"],
                              cwd=self.root, stdin=subprocess.PIPE) as worker:
            try:
                deadline = time.monotonic() + 5
                while not (self.root / "paused").exists():
                    if worker.poll() is not None or time.monotonic() >= deadline:
                        self.fail("copy did not pause")
                    time.sleep(.01)
                (self.source / "new.pgm").write_bytes(self.photo.read_bytes())
                worker.communicate(b"continue", timeout=5)
                self.assertEqual(worker.returncode, 0)
            finally:
                if worker.poll() is None:
                    worker.kill()
        self.assertEqual(inventory(self.candidate), self.reviewed)
        self.assertEqual(self.inspect(), "source changed")
        self.assertFalse((self.candidate / "new.pgm").exists())

    def test_unchanged_lengths_and_times_miss_edits(self):
        self.copy()
        self.assertEqual(self.inspect(), "bytes match")
        for name, replacement in [("grants", b"reader=off"), ("ownership", b"owner=two"),
                                  ("a.pgm", self.photo.read_bytes()[:-1] + b"x")]:
            with self.subTest(name=name):
                path = self.source / name
                original = path.read_bytes()
                info = path.stat()
                path.write_bytes(replacement)
                os.utime(path, ns=(info.st_atime_ns, info.st_mtime_ns))
                self.assertEqual(path.stat().st_size, info.st_size)
                self.assertEqual(path.stat().st_mtime_ns, info.st_mtime_ns)
                self.assertEqual(self.inspect(), "source changed")
                path.write_bytes(original)

    def test_reused_path_even_with_identical_bytes(self):
        self.copy()
        self.candidate.rename(self.root / "original-candidate")
        self.candidate.mkdir()
        for path in self.source.iterdir():
            (self.candidate / path.name).write_bytes(path.read_bytes())
        self.assertEqual(inventory(self.candidate), self.reviewed)
        self.assertEqual(self.inspect(), "path changed")

    def test_unknown_files_and_aliases(self):
        self.copy()
        extra = self.candidate / "unknown"
        extra.write_bytes(b"keep")
        self.assertEqual(self.inspect(), "review candidate")
        self.assertEqual(extra.read_bytes(), b"keep")
        (self.candidate / "alias").symlink_to(self.photo)
        self.assertEqual(self.inspect(), "unknown entry")
        self.assertEqual(inventory(self.source), self.reviewed)
