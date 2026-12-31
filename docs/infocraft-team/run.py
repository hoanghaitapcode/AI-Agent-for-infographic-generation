"""Serve only this unpacked folder, on this computer. No dependencies."""
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import sys
import webbrowser

root = Path(__file__).resolve().parent
handler = partial(SimpleHTTPRequestHandler, directory=str(root))
try:
    server = ThreadingHTTPServer(("127.0.0.1", 48142), handler)
except OSError:
    server = ThreadingHTTPServer(("127.0.0.1", 0), handler)

with server:
    url = f"http://127.0.0.1:{server.server_port}/"
    print("InfoCraft", url, " | Ctrl+C to stop", flush=True)
    if "--no-browser" not in sys.argv:
        webbrowser.open(url)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
