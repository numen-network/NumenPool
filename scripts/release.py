"""Explicit release check or side-by-side local build. No deployment."""
import argparse
import json
import re
import subprocess
import sys
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
URL = "https://api.github.com/repos/numen-network/NumenPool/releases/latest"

def version(tag):
    if not re.fullmatch(r"v?[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}",tag):
        raise ValueError("Expected a stable numeric version")
    return tuple(map(int,tag.lstrip("v").split(".")))

def check():
    with urllib.request.urlopen(urllib.request.Request(URL,headers={"Accept":"application/vnd.github+json"}),timeout=7) as r:
        tag=json.loads(r.read(1024*1024))["tag_name"]
    newer=version(tag)>version((ROOT/"VERSION").read_text().strip())
    print("New stable release" if newer else "No newer stable release",tag)
    if newer:
        print("https://github.com/numen-network/NumenPool/releases/latest")
    return newer

def stage(previous):
    old=previous.resolve(strict=True)
    if ROOT==old or old in ROOT.parents or ROOT in old.parents:
        raise ValueError("Choose separate project directories")
    if not (old/"go.mod").is_file() or "github.com/numen-network/numen-pool" not in (old/"go.mod").read_text():
        raise ValueError("Unknown previous project")
    if any((ROOT/name).exists() for name in ["secrets","config.numen.json",".env","data"]):
        raise ValueError("Use a fresh copy without operating data")
    subprocess.run(["bash","test-all.sh"],cwd=ROOT,check=True)
    print("Built side-by-side. Previous installation and all settings left in place.")
    print("No data copied, services restarted or payments initiated.")

if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    group=parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--check",action="store_true")
    group.add_argument("--stage",type=Path,metavar="PREVIOUS_SOURCE")
    args=parser.parse_args()
    if args.check:
        try:
            check()
        except (OSError,ValueError,KeyError,TypeError) as exc:
            sys.exit("Release check unavailable: "+type(exc).__name__)
    else:
        stage(args.stage)
