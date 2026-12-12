#!/bin/sh
# Generate the update-channel entry from a locally verified release archive.
set -eu
[ "$#" -eq 4 ] || { echo 'Usage: write-controller-release.sh VERSION PACKAGE_DIRECTORY NOTES_FILE OUTPUT_FILE' >&2; exit 2; }
python3 - "$@" <<'PY'
import hashlib
import json
from pathlib import Path
import re
import sys

version, root, notes_path, output = sys.argv[1:]
if not re.fullmatch(r'(?:0|[1-9][0-9]{0,8})(?:\.(?:0|[1-9][0-9]{0,8})){2}', version):
    raise SystemExit('Invalid release version')
root = Path(root)
archive = root / f'oikela-{version}-linux-amd64.tar.gz'
expected, name = (root / (archive.name + '.sha256')).read_text().strip().split()
with archive.open('rb') as source:
    digest = hashlib.file_digest(source, 'sha256').hexdigest()
if name != archive.name or digest != expected:
    raise SystemExit('Release checksum does not match the archive')
notes = Path(notes_path).read_text().strip()
if not notes or len(notes.encode()) > 12000:
    raise SystemExit('Release notes must contain 1–12000 UTF-8 bytes')
with Path(output).open('w') as target:
    json.dump({'version': version, 'archive_sha256': digest, 'notes': notes}, target, ensure_ascii=False, indent=2)
    target.write('\n')
PY
