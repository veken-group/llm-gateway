#!/usr/bin/env bash
# llm-gateway end-to-end smoke test wrapper.
# Loads .env (if present) and invokes scripts/e2e_smoke.py with Python 3.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

if [[ -f "${ROOT_DIR}/.env" ]]; then
  set -a
  # shellcheck disable=SC1091
  . "${ROOT_DIR}/.env"
  set +a
fi

if command -v python3 >/dev/null 2>&1 && python3 -c "import sys; sys.exit(0 if sys.version_info >= (3, 8) else 1)" >/dev/null 2>&1; then
  PYTHON_BIN="python3"
elif command -v python >/dev/null 2>&1; then
  PYTHON_BIN="python"
else
  echo "[e2e-smoke] Python 3.8+ is required (python3/python not found)" >&2
  exit 1
fi

exec "${PYTHON_BIN}" "${SCRIPT_DIR}/e2e_smoke.py" "$@"
