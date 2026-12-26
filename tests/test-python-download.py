"""Exercise network failures with the same update entrypoint used by cron."""

import hashlib
import http.server
import os
from pathlib import Path
import subprocess
import sys
import threading


root = Path(__file__).resolve().parents[1]
data = Path(sys.argv[1]).read_bytes()
work = Path(sys.argv[2])
bin_dir = work / "download-bin"
bin_dir.mkdir()
proxy_core = bin_dir / "envpilot-core"
proxy_core.write_text("""#!/bin/sh
if [ "$1" = python-asset ]; then
    printf '3.15.2\\t%s\\t%s\\n' "$TEST_URL" "$TEST_SHA256"
else
    exec "$REAL_CORE" "$@"
fi
""")
proxy_core.chmod(0o700)
sleeper = bin_dir / "sleep"
sleeper.write_text('#!/bin/sh\necho "$1" >> "$TEST_SLEEPS"\n')
sleeper.chmod(0o700)
sleeps = work / "delays"
prefix = work / "install"
current = prefix / "python/current"
requests = []


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_GET(self):
        requests.append(self.path)
        failure = self.path.lstrip("/")
        if failure == "recover":
            failure = ["504", "truncate", "corrupt", "ok"][len(requests) - 1]
        if failure in {"504", "429"}:
            self.send_response(int(failure))
            if failure == "429":
                self.send_header("Retry-After", "3600")
            self.end_headers()
            return
        body = data + b"wrong" if failure == "corrupt" else data
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body[:10] if failure == "truncate" else body)


with http.server.HTTPServer(("127.0.0.1", 0), Handler) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    for case, attempts in [("recover", 4), ("corrupt", 4), ("429", 1)]:
        requests.clear()
        sleeps.write_text("")
        before = current.resolve(strict=True)
        result = subprocess.run(
            ["bash", root / "envpilot.sh", "update", "python", "--mode", "online",
             "--prefix", prefix, "--yes", "--non-interactive"],
            env=dict(os.environ, ENVPILOT_CORE=str(proxy_core), NO_PROXY="*", no_proxy="*",
                     REAL_CORE=os.environ.get("ENVPILOT_CORE") or str(root / "bin/envpilot-core"),
                     TEST_SHA256=hashlib.sha256(data).hexdigest(), TEST_SLEEPS=str(sleeps),
                     TEST_URL=f"http://127.0.0.1:{server.server_port}/{case}",
                     PATH=f"{bin_dir}:{os.environ['PATH']}"),
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=30)
        assert (result.returncode == 0) == (case == "recover"), result.stdout
        assert len(requests) == attempts, (requests, result.stdout)
        assert sleeps.read_text().splitlines() == ["1", "2", "4"][:attempts - 1]
        assert (current.resolve(strict=True) != before) == (case == "recover")
        assert not list(prefix.rglob(".envpilot-download.*"))
    server.shutdown()
print("[TEST] Python recovers from 504, truncation and checksum errors; honors Retry-After.")
