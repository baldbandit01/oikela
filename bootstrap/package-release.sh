#!/usr/bin/env bash
# Build only from committed inputs. This command never publishes.
set -euo pipefail
umask 077
exec python3 -I "$(dirname -- "$0")/package_release.py" "$@"
