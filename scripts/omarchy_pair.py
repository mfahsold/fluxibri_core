#!/usr/bin/env python3
"""What the Omarchy guest shares, as a gate channel you can paste.

omarchy distributes models itself: `omarchy models share <recipe>` puts the
running model behind `tailscale serve` at
https://<guest-tailnet-name>/local-ai/<recipe>/v1, and the recipe's key only
leaves that machine over ssh (`share --export` is the one door). This
script is the other end in fluxibri's scope: it fetches that export, probes
the published listing, and prints the CHANNELS_JSON fragment — a channel
with the base, the key in `headers`, and the honest timeout for a 4-bit
model behind a lease.

Standard library only. Run it with the guest up and tailscaled signed in:

    scripts/omarchy_pair.py                  # default recipe
    scripts/omarchy_pair.py --recipe other   # another shared recipe

The fragment goes verbatim into the channel object of CHANNELS_JSON in
~/.fluxibri/powergate.env, then the gate restarts. The key never appears in
any file except that env file, and `/channels` never prints it back.
"""

import argparse
import json
import re
import sys
import urllib.error
import urllib.request

import omarchy_lease as lease

DNS_RE = re.compile(r"^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$")
KEY_RE = re.compile(r"^[A-Za-z0-9_-]{16,128}$")
DRAW_W = 10.0          # what the guest's engine burns while serving qwen3-4b
TIMEOUT_S = 600.0      # casual ask over tailnet; the lease is that slow


class PairError(Exception):
    """A step the user can act on, phrased in one line."""


def fetch_export(args, recipe):
    """`share --export` over ssh: host, dns and the recipe key."""
    proc = lease.engine_cmd(args, "share", "--export", timeout=60.0)
    text = (proc.stdout or "").strip()
    if proc.returncode != 0 or not text:
        raise PairError("share --export is answered only where the engine runs "
                        "(rc=%s): %s" % (proc.returncode,
                                         (proc.stderr or "").strip()[:200]))
    try:
        payload = json.loads(text.splitlines()[-1])
    except (ValueError, IndexError):
        raise PairError("the guest did not send JSON — is this omarchy's "
                        "engine answering on %s?" % args.ssh_host)
    dns, key, shared = payload.get("dns"), payload.get("key"), payload.get("shared")
    if not isinstance(dns, str) or not DNS_RE.match(dns):
        raise PairError("the guest sent no tailnet name (%r) — tailscaled "
                        "needs a sign-in: tailscale login in the guest" % dns)
    if not isinstance(key, str) or not KEY_RE.match(key):
        raise PairError("the guest sent an invalid key")
    if not isinstance(shared, list):
        raise PairError("the guest did not report its shares")
    if recipe not in shared:
        raise PairError("the guest is not sharing %r yet — open the lease "
                        "(scripts/omarchy_lease.py --once --share) or run "
                        "'omarchy models share %s' in the guest" % (recipe, recipe))
    return dns, key, shared


def probe_listing(dns, recipe, timeout=6.0):
    """GET the public listing the peers use: is our recipe published?
    True = route present, False = absent, None = unreachable."""
    url = "https://%s/local-ai/models.json" % dns
    try:
        with urllib.request.urlopen(url, timeout=timeout) as response:
            listing = json.loads(response.read().decode("utf-8"))
    except (urllib.error.URLError, OSError, ValueError):
        return None
    models = listing.get("models") if isinstance(listing, dict) else None
    if isinstance(models, list) and all(isinstance(m, dict) for m in models):
        return any(str(m.get("id") or m.get("recipe") or "") == recipe
                   or recipe in (m.get("recipes") or []) for m in models)
    return False


def fragment(dns, recipe, key, draw_w=DRAW_W, timeout_s=TIMEOUT_S):
    """The CHANNELS_JSON entry, ready to paste."""
    return {
        "omarchy": {
            "base": "https://%s/local-ai/%s/v1" % (dns, recipe),
            "capability": "text",
            "timeout_s": timeout_s,
            "draw_w": draw_w,
            "headers": {"Authorization": "Bearer %s" % key},
        }
    }


def describe(fragment_dict):
    """German paste instructions that hide the key."""
    channel = fragment_dict["omarchy"]
    lines = [
        "Der Kanal, den Omarchy selbst verteilt:",
        "  base      %s" % channel["base"],
        "  Schlüssel  (steckt in headers — wird nirgends ausgegeben)",
        "",
        "So kommt er ins Gate: in ~/.fluxibri/powergate.env die Klammer von",
        "CHANNELS_JSON öffnen und das Objekt hinten einfügen:",
        "",
        json.dumps(fragment_dict, indent=2),
        "",
        "Danach das Gate neu starten:",
        "  launchctl kickstart -k gui/$(id -u)/com.fluxibri.powergate",
        "Abfragen (der Leasemuss offen sein):",
        '  make ask Q="…" MOD="omarchy:qwen3-4b-llamacpp"',
    ]
    return "\n".join(lines)


def run(args):
    dns, key, shared = fetch_export(args, args.recipe)
    fragment_dict = fragment(dns, args.recipe, key)
    print(describe(fragment_dict))
    published = probe_listing(dns, args.recipe)
    if published is True:
        print("Listing erreichbar, %s ist veröffentlicht." % args.recipe)
    elif published is False:
        print("Listing erreichbar, %s fehlt darin — das Republish des "
              "Engines macht das im nächsten Status-Lauf, der Lease-Aufruf "
              "'--share' erzwingt es sofort." % args.recipe)
    else:
        print("Listing nicht erreichbar (das Netz sieht den Tailnet-Namen "
              "noch nicht) — Kanal testbar, sobald https://%s antwortet." % dns)
    if args.show_key:
        print(key)
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(
        description="Print the gate channel for the model the Omarchy guest shares")
    parser.add_argument("--recipe", default=lease.DEFAULT_RECIPE)
    parser.add_argument("--ssh-id", default=lease.DEFAULT_SSH_ID)
    parser.add_argument("--ssh-user", default=lease.DEFAULT_SSH_USER)
    parser.add_argument("--ssh-host", default=lease.DEFAULT_SSH_HOST)
    parser.add_argument("--ssh-port", type=int, default=lease.DEFAULT_SSH_PORT)
    parser.add_argument("--engine-dir", default=lease.DEFAULT_ENGINE_DIR)
    parser.add_argument("--engine", choices=("auto", "product", "checkout"),
                        default="auto")
    parser.add_argument("--show-key", action="store_true",
                        help="print the key itself at the end (for scripts)")
    args = parser.parse_args(argv)
    try:
        return run(args)
    except PairError as error:
        print("omarchy_pair: %s" % error, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
