"""Discover optional native binaries from the local installation or checkout."""

import os
from pathlib import Path

from .config import repo_root


def app_bundles():
    return (Path.home() / "Applications" / "Fluxibri.app",
            repo_root() / "build" / "menu.noindex" / "Fluxibri Dev.app")


def control_binary():
    candidates = [bundle / "Contents" / "MacOS" / "fluxibri-control" for bundle in app_bundles()]
    candidates.append(repo_root() / "build" / "control-rust" / "release" / "fluxibri-control")
    return next((path for path in candidates if path.is_file() and os.access(path, os.X_OK)), None)


def on_demand_binary():
    candidates = [
        repo_root() / "workers" / "fluxibri-on-demand",
        repo_root() / "build" / "cargo.noindex" / "release" / "fluxibri-on-demand",
    ]
    return next((path for path in candidates if path.is_file() and os.access(path, os.X_OK)), None)
