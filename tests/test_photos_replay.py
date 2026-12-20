"""Negative controls for the single-original Immich replay fixture."""
import base64
import io
from pathlib import Path
import runpy
import tarfile
import unittest

replay = runpy.run_path(str(Path(__file__).parent / "lab/photos-replay.py"))
PNG = base64.b64decode(replay["PNG"])
PATH = "upload/owner/original.png"


def library(entries):
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w") as archive:
        for name, data in entries:
            item = tarfile.TarInfo("./" + name)
            item.size = len(data)
            archive.addfile(item, io.BytesIO(data))
    return buf.getvalue()


class Replay(unittest.TestCase):
    def test_matching_library(self):
        replay["check_original"](library([("upload/.immich", b""), (PATH, PNG),
                                          ("thumbs/small.jpg", b"preview")]), PATH)

    def test_wrong_library(self):
        original = (PATH, PNG)
        other = ("library/extra.png", PNG)
        for case, entries in {
            "missing": [],
            "changed": [(PATH, PNG[:-1])],
            "duplicate": [original, original],
            "extra": [original, other],
            "moved": [other],
            "thumbnail only": [("thumbs/copy.png", PNG)],
        }.items():
            with self.subTest(case=case), self.assertRaises(ValueError):
                replay["check_original"](library(entries), PATH)
