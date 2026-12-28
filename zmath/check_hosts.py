"""Check both Go hosts, from the repository root or any directory."""
from pathlib import Path
import argparse
import subprocess
import tempfile


def check(compiler, root, output, source, host):
    name = f"zmath/{source}.zm"
    candidate = output / f"{source}_zm.go"
    subprocess.run([compiler, "check", name], cwd=root, check=True)
    subprocess.run([compiler, "emit-host", name, "-o", candidate], cwd=root, check=True)
    bundled = root / host / candidate.name
    if bundled.read_bytes().replace(b"\r\n", b"\n") != candidate.read_bytes().replace(b"\r\n", b"\n"):
        raise SystemExit(f"Mismatch in {host}/{candidate.name}. Regenerate with ZMath Code 0.1.12.")
    print(f"Verified {host}/{candidate.name} from {name}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("compiler", nargs="?", default="zmath", help="ZMath Code 0.1.12 executable")
    tool = parser.parse_args().compiler
    if Path(tool).is_file():
        tool = str(Path(tool).resolve())
    root = Path(__file__).resolve().parents[1]
    with tempfile.TemporaryDirectory(prefix="zchip-hosts-") as build:
        check(tool, root, Path(build), "background", "zchip-auto")
        check(tool, root, Path(build), "scan_workers", "zchip-server")
