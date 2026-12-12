"""Serve the local static build with its Pages headers and 404 document."""
import argparse
import functools
import http.server
import mimetypes
from pathlib import Path
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1] / "dist"


class Handler(http.server.SimpleHTTPRequestHandler):
    def end_headers(self):
        path = urlsplit(self.path).path
        for pattern, headers in self.headers_config:
            if pattern == "/*" or path.startswith(pattern.removesuffix("*")):
                for key, value in headers:
                    self.send_header(key, value)
        super().end_headers()

    def send_head(self):
        path = Path(self.translate_path(self.path))
        if path.name == "_headers" or not path.is_file() and not (path / "index.html").is_file():
            fallback = ROOT / "404.html"
            self.send_response(404)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(fallback.stat().st_size))
            self.end_headers()
            return fallback.open("rb")
        return super().send_head()


def read_headers():
    rules = []
    for line in (ROOT / "_headers").read_text().splitlines():
        if line.startswith("  "):
            key, value = line.strip().split(": ", 1)
            rules[-1][1].append((key, value))
        elif line:
            rules.append((line, []))
    return rules


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=8080)
    args = parser.parse_args()
    mimetypes.add_type("font/woff2", ".woff2")
    Handler.headers_config = read_headers()
    handler = functools.partial(Handler, directory=ROOT)
    with http.server.ThreadingHTTPServer(("127.0.0.1", args.port), handler) as server:
        print(f"Listening on http://127.0.0.1:{server.server_port}/", flush=True)
        server.serve_forever()
