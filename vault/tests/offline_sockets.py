"""Watch a StealthVault release or the native-window test for IPv4/IPv6 sockets."""

import csv
import os
import re
import socket
import subprocess
import sys
import time
from pathlib import Path


def run(*args):
    return subprocess.check_output(args, text=True, errors="replace")


def processes():
    """Return PID -> executable name without reading process arguments."""
    if sys.platform == "win32":
        rows = csv.reader(run("tasklist", "/fo", "csv", "/nh").splitlines())
        return {int(row[1]): row[0].lower() for row in rows if len(row) >= 2}
    result = {}
    if sys.platform.startswith("linux"):
        # ps comm truncates long WebKit and test executable names on Linux.
        for process in Path("/proc").iterdir():
            if process.name.isdigit():
                try:
                    result[int(process.name)] = (process / "exe").readlink().name.lower()
                except (FileNotFoundError, PermissionError, ProcessLookupError):
                    continue
        return result
    for row in run("ps", "-axo", "pid=,comm=").splitlines():
        pid, name = row.strip().split(None, 1)
        result[int(pid)] = Path(name).name.lower()
    return result


def webview(name):
    return (
        name.startswith(
            ("com.apple.webkit.", "webkitwebprocess", "webkitnetworkprocess", "webkitgpuprocess")
        )
        or name == "msedgewebview2.exe"
    )


def ip_sockets(pids):
    """Include listeners, unconnected UDP and loopback. Never inspect payloads."""
    if sys.platform == "darwin":
        result = subprocess.run(
            ["lsof", "-nP", "-a", "-p", ",".join(map(str, pids)), "-i", "-F", "pP"],
            check=False,
            capture_output=True,
            text=True,
        )
        # lsof exits 1 for an empty selection. Errors must not count as a pass.
        if result.returncode not in (0, 1) or result.stderr.strip():
            raise RuntimeError("lsof could not inspect sockets: " + result.stderr.strip())
        return [line for line in result.stdout.splitlines() if line.startswith(("p", "P"))]
    if sys.platform == "win32":
        hits = []
        for row in run("netstat", "-ano").splitlines():
            cols = row.split()
            if cols and cols[0] in ("TCP", "UDP") and cols[-1].isdigit() and int(cols[-1]) in pids:
                hits.append(" ".join(cols))
        return hits
    if sys.platform.startswith("linux"):
        hits = []
        for row in run("ss", "-H", "-n", "-t", "-u", "-a", "-p").splitlines():
            for pid in re.findall(r"pid=(\d+)", row):
                if int(pid) in pids:
                    hits.append(f"{row.split()[0]} PID {pid}")
        return hits
    raise RuntimeError("Socket observation requires macOS, Linux or Windows")


def watch(args):
    # Check process attribution before observing the vault. Binding a UDP
    # socket in this observer sends no packets and does not involve the vault.
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as control:
        control.bind(("127.0.0.1", 0))
        if not ip_sockets({os.getpid()}):
            raise RuntimeError("Socket observer could not detect its own loopback UDP control")
    baseline = processes()
    executable = Path(args[0]).resolve(strict=True)
    # XPC webviews and native messaging hosts can have independent parents.
    # Include newly launched helpers by name in the isolated desktop session.
    vault_names = {executable.name.lower(), "svault", "svault.exe"}
    with subprocess.Popen([str(executable), *args[1:]]) as child:
        samples = 0
        helpers = set()
        try:
            while child.poll() is None:
                new = {pid: name for pid, name in processes().items() if baseline.get(pid) != name}
                webviews = {pid for pid, name in new.items() if webview(name)}
                helpers.update(webviews)
                targets = {pid for pid, name in new.items() if name in vault_names}
                targets.update(webviews)
                targets.add(child.pid)
                hits = ip_sockets(targets)
                if hits:
                    owners = ", ".join(
                        f"{pid}={new.get(pid, executable.name)}" for pid in sorted(targets)
                    )
                    raise RuntimeError(f"Observed IP socket: {', '.join(hits)} (watching {owners})")
                if webviews:
                    samples += 1
                time.sleep(0.25)
        finally:
            if child.poll() is None:
                child.terminate()
        if child.returncode:
            raise RuntimeError(f"Vault or native test exited with status {child.returncode}")
        if samples == 0:
            raise RuntimeError(
                "No system webview helper was sampled; repeat in an isolated desktop session"
            )
        print(
            f"Observed {len(helpers)} webview helper(s) across {samples} socket samples with no TCP/UDP sockets"
        )


if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit(f"Usage: {os.path.basename(__file__)} VAULT_EXECUTABLE [ARG ...]")
    try:
        watch(sys.argv[1:])
    except (OSError, RuntimeError, subprocess.CalledProcessError) as exc:
        sys.exit(str(exc))
