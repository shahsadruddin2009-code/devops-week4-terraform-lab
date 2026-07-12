#!/usr/bin/env bash
# Starts a small HTTP server that stores Terraform state with locking and
# versioning on localhost:9090. Leave this running in its own terminal for
# the rest of the lab; stop it with Ctrl+C.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

exec python3 "${SCRIPT_DIR}/state_backend_server.py" --port 9090 --data-dir "${SCRIPT_DIR}/../.state-backend"
