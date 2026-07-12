#!/usr/bin/env python3
"""
Minimal Terraform HTTP backend server.

Implements the protocol Terraform's `backend "http"` expects:
  - GET  /state/<key>          -> returns current state JSON (404 if none)
  - POST /state/<key>          -> stores new state JSON (also writes a
                                   timestamped version file for history)
  - LOCK /state/<key>          -> acquires a lock (returns 200 on success,
                                   409/423 with the existing lock info if
                                   already locked)
  - UNLOCK /state/<key>        -> releases the lock (ID in body must match,
                                   unless "force" is used)

State, locks and version history are stored on disk under --data-dir so
they persist across restarts and can be inspected directly.
"""
import argparse
import json
import os
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse

DATA_DIR = None


def state_path(key):
    return os.path.join(DATA_DIR, "data", f"{key}.json")


def versions_dir(key):
    return os.path.join(DATA_DIR, "versions", key)


def lock_path(key):
    return os.path.join(DATA_DIR, "locks", f"{key}.lock.json")


def key_from_path(path):
    # Expect paths like /state/<key>
    parts = urlparse(path).path.strip("/").split("/")
    if len(parts) >= 2 and parts[0] == "state" and parts[1]:
        return parts[1]
    return None


class Handler(BaseHTTPRequestHandler):
    server_version = "TFStateBackend/1.0"

    def _send_json(self, status, payload=None):
        body = json.dumps(payload).encode() if payload is not None else b""
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if body:
            self.wfile.write(body)

    def _read_body(self):
        length = int(self.headers.get("Content-Length", 0) or 0)
        return self.rfile.read(length) if length else b""

    def log_message(self, fmt, *args):
        print(f"[state-backend] {self.address_string()} - {fmt % args}")

    # --- state read/write -------------------------------------------------

    def do_GET(self):
        key = key_from_path(self.path)
        if not key:
            self._send_json(400, {"error": "missing state key in path"})
            return
        path = state_path(key)
        if not os.path.exists(path):
            self._send_json(404)
            return
        with open(path, "rb") as f:
            data = f.read()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_POST(self):
        key = key_from_path(self.path)
        if not key:
            self._send_json(400, {"error": "missing state key in path"})
            return

        lock = self._read_lock(key)
        req_lock_id = urlparse(self.path).query
        req_id = None
        for part in req_lock_id.split("&"):
            if part.startswith("ID="):
                req_id = part[3:]
        if lock and lock.get("ID") != req_id:
            self._send_json(423, {"error": "state is locked", "lock": lock})
            return

        body = self._read_body()
        os.makedirs(os.path.dirname(state_path(key)), exist_ok=True)
        with open(state_path(key), "wb") as f:
            f.write(body)

        os.makedirs(versions_dir(key), exist_ok=True)
        ts = time.strftime("%Y%m%dT%H%M%S", time.gmtime())
        version_file = os.path.join(versions_dir(key), f"{ts}-{int(time.time()*1000)%1000:03d}.json")
        with open(version_file, "wb") as f:
            f.write(body)

        self._send_json(200)

    def do_DELETE(self):
        key = key_from_path(self.path)
        if not key:
            self._send_json(400, {"error": "missing state key in path"})
            return
        path = state_path(key)
        if os.path.exists(path):
            os.remove(path)
        self._send_json(200)

    # --- locking ------------------------------------------------------

    def _read_lock(self, key):
        path = lock_path(key)
        if not os.path.exists(path):
            return None
        with open(path, "r") as f:
            return json.load(f)

    def do_LOCK(self):
        key = key_from_path(self.path)
        if not key:
            self._send_json(400, {"error": "missing state key in path"})
            return
        body = self._read_body()
        try:
            new_lock = json.loads(body) if body else {}
        except json.JSONDecodeError:
            new_lock = {}

        existing = self._read_lock(key)
        if existing is not None:
            self._send_json(423, existing)
            return

        os.makedirs(os.path.dirname(lock_path(key)), exist_ok=True)
        with open(lock_path(key), "w") as f:
            json.dump(new_lock, f)
        self._send_json(200, new_lock)

    def do_UNLOCK(self):
        key = key_from_path(self.path)
        if not key:
            self._send_json(400, {"error": "missing state key in path"})
            return
        body = self._read_body()
        try:
            req = json.loads(body) if body else {}
        except json.JSONDecodeError:
            req = {}

        existing = self._read_lock(key)
        if existing is None:
            self._send_json(200)
            return
        if req.get("ID") and req.get("ID") != existing.get("ID"):
            self._send_json(423, existing)
            return

        os.remove(lock_path(key))
        self._send_json(200)


def main():
    global DATA_DIR
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=9090)
    parser.add_argument("--data-dir", default=os.path.join(os.path.dirname(__file__), "..", ".state-backend"))
    args = parser.parse_args()

    DATA_DIR = os.path.abspath(args.data_dir)
    for sub in ("data", "versions", "locks"):
        os.makedirs(os.path.join(DATA_DIR, sub), exist_ok=True)

    server = ThreadingHTTPServer(("0.0.0.0", args.port), Handler)
    print(f"Terraform state backend listening on http://localhost:{args.port}")
    print(f"Data directory: {DATA_DIR}")
    print("State paths are served at /state/<key> (e.g. /state/dev, /state/prod)")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\nShutting down state backend")


if __name__ == "__main__":
    main()
