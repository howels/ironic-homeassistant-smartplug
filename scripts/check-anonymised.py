"""Fail if the tree contains a private address, a LAN hostname, or a non-documentation MAC."""

from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
SKIP = {".git", "bin"}
IP = re.compile(r"\b(?:\d{1,3}\.){3}\d{1,3}\b")
MAC = re.compile(r"\b[0-9A-Fa-f]{2}(?::[0-9A-Fa-f]{2}){5}\b")
ALLOWED_IP = {"0.0.0.0"}
ALLOWED_MAC = {"00:00:5e:00:53:01"}
LAN = re.compile(r"\.(?:lan|local)\b", re.IGNORECASE)


def main() -> int:
    failed = False
    for path in ROOT.rglob("*"):
        if not path.is_file() or any(part in SKIP for part in path.parts):
            continue
        if path.suffix == ".sum":
            continue
        data = path.read_bytes()
        if b"\0" in data:
            continue
        text = data.decode(errors="replace")
        rel = path.relative_to(ROOT)
        if LAN.search(text):
            print(f"{rel}: LAN hostname", file=sys.stderr)
            failed = True
        for match in IP.findall(text):
            if match not in ALLOWED_IP:
                print(f"{rel}: address {match}", file=sys.stderr)
                failed = True
        for match in MAC.findall(text):
            if match.lower() not in ALLOWED_MAC:
                print(f"{rel}: MAC {match}", file=sys.stderr)
                failed = True
    if failed:
        return 1
    print("ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
