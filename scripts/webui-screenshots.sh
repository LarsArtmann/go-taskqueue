#!/usr/bin/env bash
# Web UI screenshots into docs/screenshots/ — thin wrapper over the
# canonical capture harness scripts/webui-shot.sh (2026-11-28 batch item 3),
# which owns the browser resolution, the seeded serve, the dead-server
# capture guard and its pinned --self-test. This wrapper only pins the
# output directory to the docs set.
set -euo pipefail
cd "$(dirname "$0")/.."
exec scripts/webui-shot.sh "$@"
