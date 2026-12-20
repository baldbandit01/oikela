"""Offline #45 fixture only. No source database, account lookup or networking."""
import base64
import csv
import hashlib
import io
import json
from pathlib import Path
import sqlite3
import sys
import tempfile


def digest(data):
    return hashlib.sha256(data).hexdigest()


def read_copy(reviewed, destination):
    catalog = Path("photos.csv").read_bytes()
    limits = Path("limits.txt").read_bytes()
    if reviewed != digest(catalog + b"\0" + limits):
        raise ValueError("review the current catalog and omissions first")
    rows = list(csv.reader(io.StringIO(catalog.decode("utf-8"), newline=""), strict=True))
    if not rows or rows.pop(0) != ["photo", "filename", "caption", "album", "owner", "intent", "sha256"]:
        raise ValueError("unexpected catalog")
    if not rows:
        raise ValueError("no originals")
    with tempfile.TemporaryDirectory(dir=destination.parent) as temp:
        staged = Path(temp) / "collection"
        db = sqlite3.connect(staged)
        try:
            db.executescript("""
                CREATE TABLE photos(photo TEXT PRIMARY KEY, filename TEXT, caption TEXT,
                    owner_label TEXT, former_intent TEXT, original BLOB);
                CREATE TABLE albums(album TEXT, photo TEXT, PRIMARY KEY(album, photo));
            """)
            for photo, filename, caption, album, owner, intent, expected in rows:
                if photo not in ("a", "b") or owner != "person-1" or intent not in ("private", "revoked"):
                    raise ValueError("unsupported ownership or sharing")
                original = Path(photo + ".png").read_bytes()
                if digest(original) != expected:
                    raise ValueError("original changed")
                record = (photo, filename, caption, owner, intent, original)
                prior = db.execute("SELECT * FROM photos WHERE photo=?", (photo,)).fetchone()
                if prior is None:
                    db.execute("INSERT INTO photos VALUES (?,?,?,?,?,?)", record)
                elif prior != record:
                    raise ValueError("inconsistent original")
                db.execute("INSERT INTO albums VALUES (?,?)", (album, photo))
            db.commit()
        finally:
            db.close()
        staged.chmod(0o600)
        destination.hardlink_to(staged)


def inspect(destination):
    db = sqlite3.connect(destination.as_uri() + "?mode=ro", uri=True)
    try:
        return {
            "originals": {key: base64.b64encode(data).decode("ascii")
                          for key, data in db.execute("SELECT photo,original FROM photos")},
            "tables": [r[0] for r in db.execute("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")],
            "photos": [[*row[:-1], digest(row[-1])] for row in db.execute("SELECT * FROM photos ORDER BY photo")],
            "albums": db.execute("SELECT * FROM albums ORDER BY album,photo").fetchall(),
        }
    finally:
        db.close()


if __name__ == "__main__":
    action, destination = sys.argv[1], Path(sys.argv[2])
    try:
        if action == "inspect":
            print(json.dumps(inspect(destination)))
        else:
            read_copy(action, destination)
    except (OSError, ValueError, sqlite3.Error, csv.Error) as error:
        sys.exit(str(error))
