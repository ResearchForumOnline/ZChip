"""Rebuild the measured repair control using two public Git trees, offline."""
import hashlib
from pathlib import Path
import shutil
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parents[2]
BASE = "dd5e3493599bca6f942e1e999c31773ab126d288"
RELEASE = "d61ebac2a73a2140d90000e7c8d3e1c6ffea8e98"
CONTROL_SHA256 = "a9b3c88b35a00b04d023cf2a617f81854198591ff102ff396ed83bb6d19d7e40"
REPAIR = (
    "zchip-auto/background_zm.go",
    "zchip-auto/health.go",
    "zchip-auto/managed_snapshot_test.go",
    "zchip-auto/vault.go",
    "zchip-auto/workload_bench_test.go",
    "zchip-code/gguf/format.go",
    "zchip-code/gguf/model_io_test.go",
    "zchip-code/gguf/model_io_zm.go",
    "zchip-code/gguf/recovery.go",
)


def unpack(rev, tree, *paths):
    archive = tree.parent / (rev + ".zip")
    subprocess.run(["git", "-c", "core.autocrlf=false", "archive", "--format=zip",
                    "-o", archive, rev, "--", *paths], check=True, cwd=ROOT)
    with zipfile.ZipFile(archive) as z:
        for name in z.namelist():
            if (name.endswith(("/", ".md")) or
                    name.split("/")[1] in ("results", "research", "mind-zmath")):
                continue
            z.extract(name, tree)


def replace(path, old, new):
    data = path.read_bytes()
    if data.count(old) != 1:
        raise ValueError("Unexpected baseline text in " + path.name)
    path.write_bytes(data.replace(old, new))


def controls(tmp, *, with_guide=False):
    """Use a fresh temporary directory. Neither tree uses the local worktree."""
    base, repair = tmp / "release", tmp / "core"
    base.mkdir()
    unpack(BASE, base, "zchip-auto", "zchip-code")
    shutil.copytree(base, repair)
    unpack(RELEASE, repair, *REPAIR)
    replace(repair / "zchip-auto/config.go", b'AppVersion = "0.3.4"', b'AppVersion = "0.3.5"')
    # Only this field and its gofmt alignment changed in the original service.
    replace(repair / "zchip-auto/service.go",
            b"\tmanaged     bool\n\thealth      Health\n\topenMonitor bool\n\tprofile     string",
            b"\tverifiedMind *VaultCounters // Protected by mu, only for the exact verified embedded bytes.\n"
            b"\tmanaged      bool\n\thealth       Health\n\topenMonitor  bool\n\tprofile      string")
    verify(repair, 116, CONTROL_SHA256)
    if not with_guide:
        return base, repair
    guide = tmp / "candidate"
    shutil.copytree(repair, guide)
    unpack(RELEASE, guide, "zchip-auto/ask_tiles_test.go", "zchip-auto/foreground_test.go",
           "zchip-auto/spiral_test.go", "zchip-auto/spiral_zm.go")
    patch = Path(__file__).resolve().parent / "guide/control-to-guide.diff"
    subprocess.run(["git", "apply", "--no-index", "--unidiff-zero", "--whitespace=error", "-"],
                   cwd=guide, check=True, input=patch.read_bytes().replace(b"\r\n", b"\n"))
    verify(guide, 120, "5b18a3b29de94a9ec38a3bd5e7bf13c1ea72982a67e5176233dbdf01754a914b")
    return base, repair, guide


def verify(tree, count, expected):
    digest = hashlib.sha256()
    files = sorted(f.relative_to(tree).as_posix() for f in tree.rglob("*") if f.is_file())
    for name in files:
        digest.update(name.encode("utf8") + b"\0" + hashlib.sha256((tree / name).read_bytes()).digest())
    if len(files) != count or digest.hexdigest() != expected:
        raise ValueError("Benchmark build inputs differ from the historical measurement")
