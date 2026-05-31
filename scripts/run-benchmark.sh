#!/usr/bin/env bash
set -euo pipefail

# run-experiment performs the paired default-scheduler and sched_ext samples,
# emitting raw perf files plus CSV/JSON summaries into REPORT_DIR.
exec "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/run-experiment.sh"
