#!/usr/bin/env python3
"""Register the factory's GitHub App and store its credentials as repository settings.

Opens a page on this machine with one button. GitHub asks you to confirm the
app, then redirects back here. The private key goes from GitHub's answer into
an Actions secret through the standard input of `gh`: it is never printed and
never written to disk. If it is lost, generate a new one in the app's settings.

Usage: hack/create-app.py [--name provider-factory-jlasut] [--repo owner/provider-factory]
"""

import argparse
import html
import json
import secrets
import subprocess
import sys
import webbrowser
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import parse_qs, urlparse

PRIVATE_KEY_SECRET = "FACTORY_APP_PRIVATE_KEY"
CLIENT_ID_VARIABLE = "FACTORY_APP_CLIENT_ID"
SLUG_VARIABLE = "FACTORY_APP_SLUG"

# No `workflows` permission: the factory must not be able to change what runs
# with a repository's secrets.
PERMISSIONS = {
    "actions": "write",
    "checks": "read",
    "contents": "write",
    "issues": "write",
    "metadata": "read",
    "pull_requests": "write",
    "statuses": "read",
}

PAGE = """<!doctype html><meta charset="utf-8"><title>Register the factory app</title>
<body style="font:16px system-ui;max-width:40rem;margin:4rem auto">
<h1>Register the factory app</h1>
<form action="https://github.com/settings/apps/new?state={state}" method="post">
<input type="hidden" name="manifest" value="{manifest}">
<button style="font:inherit;padding:.5rem 1rem">Continue on GitHub</button></form>"""


def manifest(name, repo, redirect_url):
    return {
        "name": name,
        "url": f"https://github.com/{repo}",
        "description": "Triages issues, bumps Terraform providers and cuts releases of Crossplane providers.",
        "redirect_url": redirect_url,
        "public": False,
        "default_permissions": PERMISSIONS,
        "default_events": [],
    }


def gh(*args, stdin=None):
    result = subprocess.run(["gh", *args], input=stdin, capture_output=True, text=True)
    if result.returncode != 0:
        raise RuntimeError(f"gh {args[0]} {args[1]} failed: {result.stderr.strip()}")
    return result.stdout


def store(repo, code):
    app = json.loads(gh("api", "-X", "POST", f"/app-manifests/{code}/conversions"))
    gh("secret", "set", PRIVATE_KEY_SECRET, "--repo", repo, stdin=app["pem"])
    gh("variable", "set", CLIENT_ID_VARIABLE, "--repo", repo, "--body", app["client_id"])
    gh("variable", "set", SLUG_VARIABLE, "--repo", repo, "--body", app["slug"])
    return app["slug"]


def serve(args):
    state = secrets.token_urlsafe(24)
    outcome = {}

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass  # the default log line would contain the one-time code

        def reply(self, status, body):
            self.send_response(status)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.end_headers()
            self.wfile.write(body.encode())

        def do_GET(self):
            url = urlparse(self.path)
            if url.path == "/":
                payload = json.dumps(manifest(args.name, args.repo, f"{base}/callback"))
                self.reply(200, PAGE.format(state=state, manifest=html.escape(payload, quote=True)))
                return
            query = parse_qs(url.query)
            code = query.get("code", [""])[0]
            if url.path != "/callback" or not code:
                self.reply(404, "Not found")
                return
            if not secrets.compare_digest(query.get("state", [""])[0], state):
                self.reply(400, "The state doesn't match. Start again.")
                return
            try:
                outcome["slug"] = store(args.repo, code)
                install = f"https://github.com/apps/{outcome['slug']}/installations/new"
                self.reply(200, f'<p>Stored. Now <a href="{install}">install the app</a> on the provider repositories only.')
            except (RuntimeError, KeyError, ValueError) as err:
                outcome["error"] = str(err)
                self.reply(500, "Failed. See the terminal.")

    server = HTTPServer(("127.0.0.1", args.port), Handler)
    base = f"http://127.0.0.1:{server.server_port}"
    print(f"Open {base} and follow the page. Waiting up to one hour.", flush=True)
    if not args.no_browser:
        webbrowser.open(base)
    server.timeout = 3600
    server.handle_timeout = lambda: outcome.setdefault("error", "timed out")
    while not outcome:
        server.handle_request()
    return outcome


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--name", default="provider-factory-jlasut")
    parser.add_argument("--repo", default="jonasz-lasut/provider-factory")
    parser.add_argument("--port", type=int, default=0)
    parser.add_argument("--no-browser", action="store_true")
    outcome = serve(parser.parse_args())
    if "error" in outcome:
        sys.exit(f"error: {outcome['error']}")
    print(f"Registered {outcome['slug']}. Install it: https://github.com/apps/{outcome['slug']}/installations/new")


if __name__ == "__main__":
    main()
