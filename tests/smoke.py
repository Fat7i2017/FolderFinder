"""Exercise a built Folder Finder with synthetic files and isolated preferences.

Run on Linux: python3 tests/smoke.py /path/to/FolderFinder
"""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import Request, urlopen


def main(binary):
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp) / "sample"
        root.mkdir()
        (root / "project-notes.txt").write_text("synthetic", encoding="utf8")
        env = {**os.environ, "XDG_CONFIG_HOME": str(Path(tmp) / "config")}
        with subprocess.Popen([binary, "--no-browser"], env=env, stdout=subprocess.PIPE, text=True) as app:
            try:
                url = app.stdout.readline().strip().removeprefix("Folder Finder: ")
                assert urlsplit(url).hostname == "127.0.0.1"

                def request(route, body=None, *, headers=None, expected=200):
                    data = None if body is None else json.dumps(body).encode()
                    hdrs = {"Content-Type": "application/json"} if data is not None else {}
                    hdrs.update(headers or {})
                    try:
                        res = urlopen(Request(url + route, data=data, headers=hdrs), timeout=4)
                    except HTTPError as error:
                        res = error
                    with res:
                        assert res.code == expected, (route, res.code, expected)
                        return res.read(), res.headers

                html, headers = request("")
                assert b'src="ui.js"' in html
                assert headers["Referrer-Policy"] == "no-referrer"
                assert "frame-ancestors 'none'" in headers["Content-Security-Policy"]
                assert b"fetch(" in request("ui.js")[0]
                request("status", headers={"Sec-Fetch-Site": "cross-site"}, expected=403)
                request("select", {"path": str(root)}, headers={"Content-Type": "text/plain"}, expected=415)
                request("select", {"path": str(root)})
                request("scan", {"path": str(root), "mode": "full"})
                for _ in range(100):
                    state = json.loads(request("status")[0])
                    if state["hasIndex"] and not state["busy"]:
                        break
                    time.sleep(0.05)
                else:
                    raise AssertionError("index was not saved")
                assert (root / ".folderfinder" / "index.gz").is_file()
                results = json.loads(request("search?q=project")[0])
                assert results["total"] == 1
                assert Path(results["rows"][0]["path"]) == root / "project-notes.txt"
                request("quit", {})
                assert app.wait(timeout=5) == 0
            finally:
                if app.poll() is None:
                    app.kill()
    print("Local UI, request guards, indexing and search passed.")


if __name__ == "__main__":
    main(str(Path(sys.argv[1]).resolve()))
