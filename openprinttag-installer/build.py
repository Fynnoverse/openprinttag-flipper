#!/usr/bin/env python3
"""Builds the Flipper app for every firmware and puts the installer page together.

    pip install ufbt
    python build.py --stable <checkout> [--rc <checkout>] --out <folder>

A .fap only starts on a firmware with the same API major version, so the app is
built once per firmware SDK. The result is the content of site/ plus
apps/<channel>/<firmware>-<sdk channel>/openprinttag.fap and versions.json.
"""
import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

# "origin" is what the Flipper reports as firmware_origin_fork.
FIRMWARES = [
    {
        "id": "official",
        "origin": "Official",
        "index": "https://update.flipperzero.one/firmware/directory.json",
        "sdks": ["release", "rc"],
    },
    {
        "id": "momentum",
        "origin": "Momentum",
        "index": "https://up.momentum-fw.dev/firmware/directory.json",
        "sdks": ["release", "dev"],
    },
]


def git(repo, *args):
    return subprocess.check_output(["git", "-C", str(repo), *args], text=True).strip()


def ufbt(cwd, home, *args):
    env = {**os.environ, "UFBT_HOME": str(home)}
    env.setdefault("FBT_TOOLCHAIN_PATH", str(home.parent))  # one toolchain for all SDKs
    run = subprocess.run([sys.executable, "-m", "ufbt", *args], cwd=cwd, env=env, text=True,
                         stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    print(run.stdout, flush=True)
    run.check_returncode()
    return run.stdout


def build(source, home, target):
    """Builds a copy of the app folder, returns the API version of the .fap."""
    app = home.parent / "openprinttag"
    shutil.rmtree(app, ignore_errors=True)
    shutil.copytree(source, app, ignore=shutil.ignore_patterns("dist", ".vscode"))
    output = ufbt(app, home)
    target.parent.mkdir(parents=True)
    shutil.copy(app / "dist" / "openprinttag.fap", target)
    return re.search(r"API: (\d+\.\d+)", output).group(1)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--stable", type=Path, required=True)
    parser.add_argument("--rc", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()

    out = args.out.resolve()
    shutil.copytree(Path(__file__).parent / "site", out)

    repos = {"stable": args.stable}
    # Same app source in both branches: there is no release candidate to offer.
    if args.rc and git(args.rc, "rev-parse", "HEAD:openprinttag") != git(args.stable, "rev-parse", "HEAD:openprinttag"):
        repos["rc"] = args.rc

    channels = {}
    for name, repo in repos.items():
        fam = (repo / "openprinttag" / "application.fam").read_text(encoding="utf-8")
        commit, date = git(repo, "log", "-1", "--format=%h %cs", "--", "openprinttag").split()
        channels[name] = {
            "version": re.search(r'fap_version="([^"]+)"', fam).group(1),
            "commit": commit,
            "date": date,
            "builds": [],
        }

    # Always the same folder: the .fap holds a checksum of its debug file, which
    # contains the paths. The page recognises an installed version by its MD5, so
    # equal sources must give equal files.
    tmp = Path(tempfile.gettempdir()) / "openprinttag-installer"
    shutil.rmtree(tmp, ignore_errors=True)
    tmp.mkdir()
    try:
        for firmware in FIRMWARES:
            for sdk in firmware["sdks"]:
                label = f"{firmware['id']}-{sdk}"
                home = tmp / label
                home.mkdir()
                try:
                    ufbt(tmp, home, "update", f"--index-url={firmware['index']}", f"--channel={sdk}")
                    sdk_version = json.loads((home / "current" / "ufbt_state.json").read_text())["version"]
                    for name, repo in repos.items():
                        file = f"apps/{name}/{label}/openprinttag.fap"
                        api = build(repo / "openprinttag", home, out / file)
                        data = (out / file).read_bytes()
                        channels[name]["builds"].append({
                            "firmware": firmware["origin"],
                            "sdk": sdk_version,
                            "api": api,
                            "file": file,
                            "md5": hashlib.md5(data).hexdigest(),
                        })
                except subprocess.CalledProcessError:
                    # A broken preview SDK must not keep the released ones off the page.
                    if sdk == "release":
                        raise
                    print(f"::warning::{label} was skipped, see the log above", flush=True)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)

    versions = {"channels": channels}
    (out / "versions.json").write_text(json.dumps(versions, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
