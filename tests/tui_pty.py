"""Run with python3 tests/tui_pty.py from localvault/. Uses a throwaway vault."""

import base64
import contextlib
import fcntl
import json
import os
import pty
import re
import select
import shlex
import signal
import sqlite3
import subprocess
import tempfile
import termios
import time
import unittest
from pathlib import Path

TRUSTED_BACKUP_PROMPT = b"Trusted backup file (relative or absolute, Enter to go back): "


class Terminal(contextlib.AbstractContextManager):
    def __init__(self, binary, store, command="tui", *args, stdout=None, cwd=None):
        self.command = command
        self.fd, self.slave = pty.openpty()
        self.original_mode = termios.tcgetattr(self.slave)

        def acquire_terminal():
            os.setsid()
            fcntl.ioctl(0, termios.TIOCSCTTY, 0)

        # Keep a shell attached after LocalVault exits, just as it would be
        # at a user's prompt. Check its next input without executing it.
        driver = (
            '/bin/sh -c \'printf "VAULT_PID=%s\\n" "$$" >&2; exec "$@"\' vault "$@"; '
            'status=$?; printf "VAULT_EXIT=%d\\n" "$status" >&2; '
            'IFS= read -r next; printf "NEXT=<%s>\\n" "$next" >&2; exit "$status"'
        )
        # Exercise the remote-terminal clipboard protocol without changing
        # the developer's desktop clipboard.
        self.proc = subprocess.Popen(
            ["/bin/sh", "-c", driver, "vault-test", binary, command, "-keystore", store, *args],
            stdin=self.slave,
            stdout=self.slave if stdout is None else stdout,
            stderr=self.slave,
            cwd=cwd,
            # This single-threaded harness must acquire the controlling PTY before exec.
            preexec_fn=acquire_terminal,  # noqa: PLW1509
            env={**os.environ, "SSH_TTY": os.ttyname(self.slave)},
        )
        self.buffer = b""
        self.vault_pid = int(self.expect(rb"VAULT_PID=(\d+)\r\n")[1])

    def expect(self, pattern):
        deadline = time.monotonic() + 15
        while True:
            match = re.search(pattern, self.buffer)
            if match:
                self.buffer = self.buffer[match.end() :]
                return match
            if re.search(rb"(?:^|\r\n)VAULT_EXIT=\d+\r\n", self.buffer):
                raise AssertionError(f"vault exited before {pattern!r}: {self.buffer[-512:]!r}")
            timeout = max(0, deadline - time.monotonic())
            if not select.select([self.fd], [], [], timeout)[0]:
                raise AssertionError(f"terminal did not reach {pattern!r}")
            chunk = os.read(self.fd, 65536)
            if not chunk:
                raise AssertionError(f"terminal closed before {pattern!r}")
            self.buffer += chunk

    def line(self, value):
        os.write(self.fd, value + b"\n")

    def menu(self, command):
        self.expect(rb"\r\n> ")
        self.line(command)

    def answer(self, prompt, answer):
        self.expect(re.escape(prompt))
        if b"password" in prompt:
            assert not termios.tcgetattr(self.fd)[3] & termios.ECHO, "password input is visible"
        self.line(answer)

    def backup_path(self, directory, path):
        self.expect(re.escape(os.fsencode(f'Current directory: "{directory.resolve()}"')))
        self.answer(b"Backup path (relative or absolute, Enter to cancel): ", os.fsencode(path))

    def response_path(self, directory, path):
        self.expect(re.escape(os.fsencode(f'Current directory: "{directory.resolve()}"')))
        self.answer(
            b"New response file (relative or absolute, Enter to cancel): ", os.fsencode(path)
        )

    def saved_response(self, destination):
        self.expect(re.escape(os.fsencode(f'Saved response to "{destination}".')))

    def paste(self, request):
        self.menu(b"sign")
        self.expect(rb"blank Enter to go back\):\r+\n")
        # Read back each chunk as a terminal emulator would while pasting.
        while len(request) > 512:
            os.write(self.fd, request[:512])
            self.expect(re.escape(request[:512]))
            request = request[512:]
        self.line(request)

    def approval(self, approve):
        code = self.expect(rb"type the code (\w{4}).*?rejects\): ")[1]
        self.line(code if approve else b"")

    def review_limit(self, key, value):
        self.menu(b"config")
        self.answer(b"Setting to change (maxGas or maxFeePerGasGwei; Enter to go back): ", key)
        self.answer(b"New " + key + b": ", value)

    def finish(self, expected_code):
        if expected_code == 130:
            self.expect(
                b"Vault session closed"
                if self.command == "tui"
                else b"No signed response was written"
            )
        self.expect(b"VAULT_EXIT=" + str(expected_code).encode() + rb"\r\n")
        # A readiness check processes macOS's transient PENDIN flag after canonical
        # mode is restored, without consuming input or letting the shell exit.
        select.select([self.slave], [], [], 0)
        assert termios.tcgetattr(self.slave) == self.original_mode, "terminal mode not restored"
        self.line(b"sentinel")
        assert self.expect(rb"NEXT=<([^\r\n]*)>")[1] == b"sentinel", "paste left for shell"
        assert self.proc.wait(timeout=5) == expected_code

    def delayed_tail(self):
        # An inert fragment without Enter must be consumed before the shell
        # reads the sentinel in finish().
        time.sleep(0.1)
        os.write(self.fd, b"trailing-marker")

    def __exit__(self, *exc):
        self.proc.kill()
        os.close(self.fd)
        os.close(self.slave)
        self.proc.wait(timeout=5)


class TestTUI(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        build = tempfile.TemporaryDirectory()
        cls.addClassCleanup(build.cleanup)
        binaries = Path(build.name).resolve()
        subprocess.run(["make", "build", f"OUT_DIR={binaries}"], check=True)
        cls.vault = binaries / "localvault"
        cls.tool = binaries / "lvtool"

    def transfer_request(self, recipient, nonce=0, *, sender=None, gas=None):
        args = [
            self.tool,
            "request",
            "-from",
            sender or recipient,
            "-to",
            recipient,
            "-value",
            "0.01",
            "-nonce",
            str(nonce),
        ]
        if gas is not None:
            args.extend(["-gas", str(gas)])
        return subprocess.check_output(args).strip()

    def assert_error_before_prompt(self, directory, command, args, message):
        result = subprocess.run(
            [self.vault, command, "-keystore", "store", *args],
            cwd=directory,
            start_new_session=True,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            check=False,
        )
        self.assertEqual(result.returncode, 1)
        self.assertNotIn(b"controlling terminal", result.stderr)
        self.assertIn(message, result.stderr.decode())

    def test_cli_usage_errors(self):
        for args, diagnostic in [
            (["sign", "--keystore"], "flag needs an argument"),
            (["restore", "--invalid"], "flag provided but not defined"),
            (["version", "--invalid"], "flag provided but not defined"),
        ]:
            with self.subTest(args=args):
                result = subprocess.run(
                    [self.vault, *args], capture_output=True, text=True, check=False
                )
                self.assertEqual(result.returncode, 2)
                self.assertEqual(result.stderr.count(diagnostic), 1)
                self.assertIn(f"Usage: localvault {args[0]}", result.stderr)

    def test_source_run_follow_up(self):
        with tempfile.TemporaryDirectory() as tmp:
            vault = Path(tmp).resolve() / "test vault's keys"
            result = subprocess.run(
                ["go", "run", ".", "accounts", "-keystore", vault],
                capture_output=True,
                text=True,
                check=True,
            )
            args = shlex.split(result.stderr.split("Create one with ", 1)[1])
            self.assertEqual(args[:2], ["go", "-C"])
            self.assertEqual(args[-5:], ["run", ".", "new", "-keystore", str(vault)])
            # The source-run process has exited. Run its suggested command
            # in help mode from another directory, without creating a vault.
            reopened = subprocess.run(
                [*args, "--help"], cwd=tmp, capture_output=True, text=True, check=False
            )
            self.assertEqual(reopened.returncode, 0, reopened.stderr)
            self.assertIn("Usage: localvault new", reopened.stderr)

    def test_cli_errors_before_terminal(self):
        with tempfile.TemporaryDirectory() as tmp:
            d = Path(tmp)
            address = "0x" + "12" * 20
            (d / "request").write_bytes(self.transfer_request(address))
            (d / "junk").write_text("{}")
            (d / "partial").write_bytes(b"LVBACKUP\x01")
            (d / "archive-header").write_bytes(b"LVBACKUP\x01" + bytes(128))
            (d / "file").touch()
            for command, args, message in [
                ("verify-backup", ["q"], "open q: no such file"),
                ("import", ["q"], "open q: no such file"),
                ("restore", ["q"], "open q: no such file"),
                ("verify-backup", ["junk"], "keystore"),
                ("import", ["junk"], "keystore"),
                ("restore", ["partial"], "archive"),
                ("import", ["archive-header"], "use restore"),
                ("backup", ["file/out"], "directory"),
                ("export", [address, "out/"], "filename"),
                ("backup", ["missing/out"], "missing"),
                ("export", [address, "missing/out"], "missing"),
                ("sign", ["-o", "missing/out", "request"], "missing"),
                ("backup", ["out/"], "filename"),
                ("backup", ["out"], "vault.json"),
                ("export", [address, "out"], "vault.json"),
                ("sign", ["request"], "vault.json"),
                ("sign", ["bad-request"], "bad-request"),
                ("config", ["set", "maxGas", "1"], "at least"),
            ]:
                with self.subTest(command=command, args=args):
                    self.assert_error_before_prompt(d, command, args, message)
            self.assertFalse((d / "store").exists())
            self.assertFalse((d / "out").exists())

    def test_reserved_outputs_before_password_or_approval(self):
        with tempfile.TemporaryDirectory() as tmp:
            d = Path(tmp)
            (d / "store").mkdir()
            (d / "alias").symlink_to(d / "store", target_is_directory=True)
            address = "0x" + "12" * 20
            for command, args in [
                ("backup", ["alias/vault.json.tmp"]),
                ("export", [address, "alias/config.json"]),
                ("sign", ["-o", "alias/history.sqlite", "request"]),
            ]:
                with self.subTest(command=command):
                    self.assert_error_before_prompt(
                        d, command, args, "reserved by the active vault"
                    )
            self.assertEqual(list((d / "store").iterdir()), [])

    def test_cli_unusable_vault_before_terminal(self):
        with tempfile.TemporaryDirectory() as tmp:
            d = Path(tmp)
            store = d / "store"
            store.mkdir()
            address = "0x" + "12" * 20
            (d / "request").write_bytes(self.transfer_request(address))

            # Structurally valid encrypted fields are enough for the lock check.
            # None of these commands should reach decryption.
            def zeros(size):
                return base64.b64encode(bytes(size)).decode()

            fixture = json.dumps(
                {
                    "format": "localvault-vault",
                    "version": 3,
                    "historyCheckpoint": {"nonce": zeros(12), "ciphertext": zeros(56)},
                    "kdf": {"name": "scrypt", "n": 2, "r": 8, "p": 1, "salt": zeros(32)},
                    "masterKey": {"nonce": zeros(12), "ciphertext": zeros(48)},
                }
            )
            (d / "key").write_text(fixture)
            with (store / "vault.lock").open("w") as lock:
                for contents, message in [("{}", "not a LocalVault file"), (fixture, "in use")]:
                    (store / "vault.json").write_text(contents)
                    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                    for command, args in [
                        ("accounts", []),
                        ("new", []),
                        ("export", [address, "out"]),
                        ("import", ["key"]),
                        ("backup", ["out"]),
                        ("sign", ["request"]),
                    ]:
                        with self.subTest(command=command, error=message):
                            self.assert_error_before_prompt(d, command, args, message)
            self.assertFalse((d / "out").exists())

    def test_locked_verify_checks_path_before_password(self):
        with tempfile.TemporaryDirectory() as tmp:
            d = Path(tmp).resolve()
            (d / "other.json").write_text("{}")
            long_file = d / ("a" * 200) / ("b" * 200) / ("c" * 125) / "café file.json"
            long_file.parent.mkdir(parents=True)
            long_file.write_text("{}")
            (d / "nightly ").write_text("{}")
            (d / "partial.lvbackup").write_bytes(b"LVBACKUP\x01")
            with Terminal(self.vault, d / "store", cwd=d) as t:
                for path, message in [
                    (b"q", b"no such file or directory"),
                    (b".", b"regular file"),
                    (os.fsencode(f'"{long_file}"'), b"keystore"),
                    (os.fsencode(f"'{long_file}'"), b"keystore"),
                    (b"nightly\\ ", b"keystore"),
                    (b"other.json", b"keystore"),
                    (b"partial.lvbackup", b"invalid backup archive size"),
                    (b"", None),
                ]:
                    with self.subTest(path=path):
                        t.menu(b"verify")
                        t.expect(re.escape(os.fsencode(f'Current directory: "{d}"')))
                        t.answer(TRUSTED_BACKUP_PROMPT, path)
                        output = t.expect(rb"(?s)^(.*?)\[Locked\]")[1]
                        self.assertNotIn(b"Backup password:", output)
                        if message is None:
                            self.assertNotIn(b"Error:", output)
                        else:
                            self.assertIn(message, output)
                t.menu(b"q")
                t.finish(0)

    def test_cli_publication(self):
        with tempfile.TemporaryDirectory() as tmp, contextlib.ExitStack() as resources:
            d = Path(tmp).resolve()
            vault, tool, store = self.vault, self.tool, d / "store"
            pw = b"throwaway CLI passphrase"
            with Terminal(vault, store, "new") as t:
                t.answer(b"New vault password: ", pw)
                t.answer(b"Repeat vault password: ", pw)
                addr = t.expect(rb"\r\n(0x[0-9a-fA-F]{40})\r\n")[1]
                t.finish(0)

            # One file fills the output path after preflight. The other output
            # is a real pipe whose reader has already closed.
            read_fd, write_fd = os.pipe()
            os.close(read_fd)
            broken_pipe = resources.enter_context(os.fdopen(write_fd, "wb"))
            dest = d / "output.json"
            stored = []
            for nonce, mode in enumerate(("file", "pipe")):
                req = d / f"{mode}-request.json"
                req.write_bytes(self.transfer_request(addr, nonce) + b"\n")
                args = ["-o", dest] if mode == "file" else []
                with Terminal(
                    vault, store, "sign", *args, req, stdout=broken_pipe if mode == "pipe" else None
                ) as t:
                    t.approval(True)
                    if mode == "file":
                        dest.write_bytes(b"existing output")
                    t.answer(b"Vault password: ", pw)
                    req_id = json.loads(req.read_bytes())["id"].encode()
                    msg = t.expect(
                        rb"signed request "
                        + re.escape(req_id)
                        + rb" \(transaction (0x[0-9a-f]{64})\).*?Open history in the unlocked TUI"
                    )
                    stored.append((req, msg[1]))
                    t.finish(1)
            self.assertEqual(dest.read_bytes(), b"existing output")

            # Keep a shared SQLite read lock until the CLI has actually begun
            # its write transaction. The rollback journal marks that point.
            database = store / "history.sqlite"
            with contextlib.closing(sqlite3.connect(database)) as reader:
                self.assertEqual(
                    reader.execute("pragma journal_mode=delete").fetchone(), ("delete",)
                )
                reader.execute("begin")
                reader.execute("select count(*) from sqlite_schema").fetchone()
                interrupted = d / "interrupted.json"
                with Terminal(vault, store, "sign", "-o", interrupted, stored[0][0]) as t:
                    t.approval(True)
                    t.answer(b"Vault password: ", pw)
                    deadline = time.monotonic() + 10
                    while not (store / "history.sqlite-journal").exists():
                        self.assertLess(
                            time.monotonic(), deadline, "CLI did not reach the history write"
                        )
                        time.sleep(0.01)
                    os.kill(t.vault_pid, signal.SIGTERM)
                    t.finish(130)
                self.assertFalse(interrupted.exists())

            # Recover and verify both failed deliveries. The interrupted write
            # must not have committed a third row while our read lock was held.
            with Terminal(vault, store, cwd=d) as t:
                t.menu(b"unlock")
                t.answer(b"Vault password: ", pw)
                for index, (req, tx_hash) in enumerate(stored, 1):
                    t.menu(b"history")
                    self.assertNotIn(b"#3  Signed", t.expect(rb"(?s)^.*?#2  Signed")[0])
                    entry_prompt = b"Entry number (Enter to go back): "
                    t.answer(entry_prompt, b"9999")
                    t.expect(b"choose an entry number from this page")
                    t.answer(entry_prompt, str(index).encode())
                    t.expect(re.escape(tx_hash))
                    prompt = b"Stored response: show | copy | save (Enter to go back): "
                    t.answer(prompt, b"save")
                    recovered = d / f"recovered-{index}.json"
                    t.response_path(d, recovered)
                    t.saved_response(recovered)
                    t.answer(prompt, b"")
                    t.answer(b"Entry number (Enter to go back): ", b"")
                    subprocess.run(
                        [tool, "verify", req, recovered], check=True, stdout=subprocess.PIPE
                    )
                t.menu(b"quit")
                t.finish(0)

    def test_concurrent_limit_updates(self):
        with tempfile.TemporaryDirectory() as tmp:
            limits = Path(tmp) / "fresh" / "nested" / "limits"
            with Terminal(self.vault, limits) as a, Terminal(self.vault, limits) as b:
                a.review_limit(b"maxGas", b"200000")
                b.review_limit(b"maxFeePerGasGwei", b"100")
                for terminal in (a, b):
                    terminal.expect(re.escape(b"0.005 ETH, then 0.01 ETH."))
                a.approval(True)
                a.expect(b"Saved ")
                b.approval(True)
                b.expect(b"limits changed during approval")
                self.assertEqual(
                    json.loads((limits / "config.json").read_text()), {"maxGas": 200000}
                )
                b.review_limit(b"maxFeePerGasGwei", b"100")
                b.expect(re.escape(b"0.01 ETH, then 0.02 ETH."))
                b.approval(True)
                b.expect(b"Saved ")
                for terminal, command in ((a, b"quit"), (b, b"q")):
                    terminal.menu(command)
                    terminal.finish(0)

    def test_stealth_profile_cli_and_tui(self):
        pw = b"throwaway-test-password"
        with tempfile.TemporaryDirectory() as tmp:
            store = Path(tmp) / "sa1-vault"
            with Terminal(self.vault, store) as t:
                t.menu(b"stealth")
                t.expect(b"choose unlock first")
                t.menu(b"unlock")
                t.answer(b"New vault password: ", pw)
                t.answer(b"Repeat vault password: ", pw)
                t.menu(b"new")
                account = t.expect(rb"New account: (0x[0-9A-Fa-f]{40})")[1]
                t.menu(b"stealth")
                t.answer(b"Stealth: init | show | scan (Enter to go back): ", b"init")
                t.answer(b"Stealth profile account number (Enter to go back): ", b"1")
                t.expect(b"Profile created")
                meta = t.expect(rb"(st:eth:0x[0-9a-f]{132})")[1]
                t.expect(re.escape(b"\x1b]52;c;" + base64.b64encode(meta) + b"\x07"))
                t.menu(b"stealth")
                t.answer(b"Stealth: init | show | scan (Enter to go back): ", b"scan")
                t.expect(rb"blank Enter to go back\):\r+\n")
                request = b'{"v":1,"id":"scan1","method":"stealthScan","params":{"chainId":11155111,"announcements":[]}}'
                response = b'{"v":1,"id":"scan1","result":{"matches":[]}}'
                t.line(request)
                transcript = t.expect(rb"(?s)(.*?)Scan complete")[1]
                self.assertNotIn(request, transcript)
                t.expect(rb"Announcements checked  0\r+\nMatching addresses     0")
                t.expect(re.escape(response))
                t.expect(re.escape(b"\x1b]52;c;" + base64.b64encode(response) + b"\x07"))
                result_menu = b"Press Enter to go back, or type copy to copy the response again: "
                t.answer(result_menu, b"show")
                t.expect(re.escape(response))
                t.answer(result_menu, b"copy")
                t.expect(re.escape(b"\x1b]52;c;" + base64.b64encode(response) + b"\x07"))
                t.answer(result_menu, b"back")
                t.menu(b"quit")
                t.finish(0)

            with Terminal(self.vault, store, "stealth", "show", account) as t:
                t.answer(b"Vault password: ", pw)
                t.expect(re.escape(meta))
                t.finish(0)
            with Terminal(self.vault, store, "stealth", "init", account) as t:
                t.answer(b"Vault password: ", pw)
                t.expect(b"already has a stealth profile")
                t.finish(1)

    def test_session(self):
        with tempfile.TemporaryDirectory() as tmp:
            d = Path(tmp).resolve()
            vault, store = self.vault, d / "store"
            with Terminal(vault, store, cwd=d) as t:
                t.menu(b"acounts")
                t.expect(b"Error: choose a command from the menu")
                t.menu(b"sign")
                t.expect(b"Error: choose unlock first")
                t.menu(b"history")
                t.expect(b"Error: choose unlock first")
                t.menu(b"accounts")  # addresses are encrypted until unlock
                t.expect(b"Error: choose unlock first")
                t.menu(b"config")
                t.expect(b"not present; using defaults")
                t.expect(rb"maxGas +100000 +100000")
                t.answer(b"Setting to change (maxGas or maxFeePerGasGwei; Enter to go back): ", b"")
                t.menu(b'{"v":1}')
                t.expect(b"Error: choose sign first, then paste the request")
                t.menu(b"x" * 600)
                t.expect(b"Error: choose sign first, then paste the request")
                t.menu(b"unlock")
                for prompt in [b"New vault password: ", b"Repeat vault password: "]:
                    t.expect(prompt)
                    t.line(b"throwaway-test-password")
                t.menu(b"backup")
                t.expect(b"add or import an account first")
                t.menu(b"new")
                addr = t.expect(rb"New account: (0x[0-9A-Fa-f]{40})")[1]
                t.menu(b"history")
                t.expect(b"No signing history yet")
                self.assertFalse((store / "history.sqlite").exists())
                for command in (b"backup", b"export"):
                    t.menu(command)
                    if command == b"backup":
                        t.backup_path(d, "missing/out")
                    else:
                        t.answer(b"Account number to export (Enter to go back): ", b"1")
                        t.answer(b"Export format [localvault] or v3: ", b"")
                        t.answer(
                            b"New encrypted export file (relative or absolute, Enter to go back): ",
                            b"missing/out",
                        )
                    output = t.expect(rb"(?s)^(.*?)\[Unlocked\]")[1]
                    self.assertIn(b"missing", output)
                    self.assertIn(b"Error:", output)
                    self.assertNotIn(b"password", output)
                early = d / "before-signing.lvbackup"
                t.menu(b"backup")
                t.backup_path(d, early.name)
                t.answer(b"Vault password: ", b"throwaway-test-password")
                t.expect(re.escape(b"1 account(s), 0 signed transaction record(s)"))
                self.assertTrue(early.is_file())
                t.menu(b"restore")
                t.answer(b"Backup file (.lvbackup, Enter to cancel): ", b"missing.lvbackup")
                t.expect(re.escape(b"Error: open missing.lvbackup: no such file or directory"))
                t.menu(b"restore")
                t.answer(b"Backup file (.lvbackup, Enter to cancel): ", os.fsencode(early.name))
                t.answer(b"New vault directory (Enter to cancel): ", b"")
                t.menu(b"verify")
                t.answer(TRUSTED_BACKUP_PROMPT, os.fsencode(early))
                t.answer(b"Backup password: ", b"throwaway-test-password")
                t.expect(b"Archive verified")
                with (store / "vault.lock").open() as lock, self.assertRaises(BlockingIOError):
                    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)

                self.check_signed_responses(t, d, addr)

                t.paste(self.transfer_request(addr, 2).ljust(32769))
                t.expect(b"exceeds 32768 bytes")
                t.paste(self.transfer_request(addr, 2) + b"\nyes\n")
                t.expect(b"unexpected input after the envelope")
                t.paste(self.transfer_request(addr, 2, sender=b"0x" + b"12" * 20))
                t.expect(b"account not found in vault")
                # Change a limit: the effect is explained and needs a fresh code.
                t.menu(b"config")
                t.answer(
                    b"Setting to change (maxGas or maxFeePerGasGwei; Enter to go back): ", b"maxGas"
                )
                t.answer(b"New maxGas: ", b"30000")
                t.expect(re.escape(b"Change maxGas from 100000 to 30000 (recommended: 100000)."))
                t.approval(True)
                t.expect(b"Saved ")
                # A request above the limit is still reviewed in full, then
                # refused without asking for an approval code.
                t.paste(self.transfer_request(addr, 2, gas=40000))
                t.expect(b"Error: unsupported request: gas limit 40000")
                self.assertNotIn(b"type the code", t.buffer)
                t.menu(b"config")
                t.expect(rb"\(loaded\)")
                t.answer(
                    b"Setting to change (maxGas or maxFeePerGasGwei; Enter to go back): ", b"maxGas"
                )
                t.answer(b"New maxGas: ", b"500000")
                t.expect(b"WARNING: maxGas is above the recommended 100000")
                t.approval(False)
                t.expect(b"Error: rejected by user; limits unchanged")
                self.assertEqual(json.loads((store / "config.json").read_text()), {"maxGas": 30000})
                (store / "config.json").unlink()
                t.menu(b"lock")
                t.expect(rb"\[Locked\]")
                with (store / "vault.lock").open() as lock:
                    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                t.menu(b"unlock")
                t.expect(b"Vault password: ")
                t.line(b"wrong-password")
                t.expect(b"wrong password")
                t.menu(b"unlock")
                t.expect(b"Vault password: ")
                t.line(b"throwaway-test-password")
                t.menu(b"show")
                t.expect(b"no signed response")

                backup = os.fsencode(d / "encrypted-backup")
                t.menu(b"export")
                t.answer(b"Account number to export (Enter to go back): ", b"1")
                t.answer(b"Export format [localvault] or v3: ", b"")
                t.answer(
                    b"New encrypted export file (relative or absolute, Enter to go back): ", backup
                )
                t.answer(b"Confirm vault password to export this key: ", b"wrong-password")
                t.expect(b"wrong password")
                self.assertFalse(os.path.exists(backup))
                t.menu(b"export")
                t.answer(b"Account number to export (Enter to go back): ", b"1")
                t.answer(b"Export format [localvault] or v3: ", b"")
                t.answer(
                    b"New encrypted export file (relative or absolute, Enter to go back): ", backup
                )
                t.answer(b"Confirm vault password to export this key: ", b"throwaway-test-password")
                t.answer(b"New export password: ", b"throwaway-backup")
                t.answer(b"Repeat export password: ", b"throwaway-backup")
                t.expect(b"Exported " + addr)
                t.menu(b"sign")
                t.expect(b"blank Enter to go back")
                os.write(t.fd, b"\x03")
                t.delayed_tail()
                t.finish(130)

            with (store / "vault.lock").open() as lock:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)

            for command in ("inspect", "sign"):
                with self.subTest(command=command), Terminal(vault, store, command) as t:
                    t.expect(rb"Paste the request envelope and press Enter:\r+\n")
                    settings = store / "config.json"
                    settings.write_text('{"maxGas":30000}')
                    t.line(self.transfer_request(addr, gas=40000))
                    t.expect(b"maxGas limit of 30000")
                    t.finish(3)
                    settings.unlink()

            self.check_cli_sign_interrupts(d, store)

            self.check_backup_recovery(d, store, addr)

            self.check_terminal_interrupts(d, store, addr)

            with Terminal(vault, d / "restore") as t:
                t.menu(b"verify")
                t.answer(TRUSTED_BACKUP_PROMPT, backup)
                t.answer(b"Backup password: ", b"throwaway-backup")
                t.expect(rb"Backup verified: 1 account\(s\)\.\r\n" + addr)
                t.menu(b"unlock")
                for prompt in [b"New vault password: ", b"Repeat vault password: "]:
                    t.answer(prompt, b"throwaway-restore")
                t.menu(b"import")
                t.answer(TRUSTED_BACKUP_PROMPT, backup)
                t.answer(b"Backup password: ", b"throwaway-backup")
                t.expect(b"Imported 1 account")
                t.menu(b"accounts")
                t.expect(b"1  " + addr)
                t.answer(b"Account number to copy (Enter to go back): ", b"1")
                t.expect(re.escape(b"\x1b]52;c;" + base64.b64encode(addr) + b"\x07"))
                t.menu(b"quit")
                # This fragment arrives after quit has been read. The TUI
                # must consume it before the next terminal reader takes over.
                t.expect(rb"quit\r\n")
                t.delayed_tail()
                t.finish(0)

    def check_signed_responses(self, t, d, addr):
        for nonce in (0, 1):
            req = self.transfer_request(addr, nonce)
            if nonce == 1:
                t.paste(req)
                t.approval(False)
                rejected = t.expect(rb"(?s)^(.*?\r\n)> ")[1]
                self.assertIn(b"rejected by user", rejected)
                self.assertNotIn(b"\x1b]52;", rejected)
                self.assertNotIn(b"Last signed response", rejected)
                t.line(b"copy")
                t.expect(b"no signed response")
            # Test the actual 32 KiB raw input boundary with a valid request.
            t.paste(req.ljust(32768) if nonce == 0 else req)
            t.approval(True)
            response = t.expect(rb"Paste this response into WalletChan:\r\n([^\r\n]+)\r\n")[1]
            self.assertEqual(json.loads(req)["id"], json.loads(response)["id"])
            clipboard_write = re.escape(b"\x1b]52;c;" + base64.b64encode(response) + b"\x07")
            t.expect(clipboard_write)  # automatic, before any menu command
            t.expect(re.escape(b"Clipboard copy requested. Paste now to check."))
            t.expect(
                re.escape(b"Last signed response (this session): show | copy | save | dismiss")
            )
            t.menu(b"")
            self.assertEqual(t.expect(rb"(?s)^.*?> ")[0], b"\r\n> ")
            t.line(b"show")
            t.expect(re.escape(response))
            t.menu(b"sign")
            t.expect(rb"blank Enter to go back\):\r+\n")
            t.line(b"")
            t.menu(b"copy")
            t.expect(clipboard_write)
            t.expect(
                re.escape(b"Use show to copy the JSON manually or save to write it to a file.")
            )
            t.menu(b"save")
            # Typed or dragged in the shell's style: escaped space, padding.
            dest = d / f"response {nonce}"
            path_input = dest.name if nonce == 0 else dest
            t.response_path(d, b"  " + os.fsencode(path_input).replace(b" ", b"\\ ") + b" ")
            t.saved_response(dest)
            self.assertEqual(dest.read_bytes(), response)
            (d / "request").write_bytes(req)
            subprocess.run(
                [self.tool, "verify", d / "request", dest], check=True, stdout=subprocess.PIPE
            )
            if nonce == 1:
                t.menu(b"save")
                t.response_path(d, "response 0")
                result = t.expect(rb"(?s)^(.*?\r\n)> ")[1]
                self.assertIn(b"already exists", result)
                self.assertNotIn(b"Saved response", result)
                self.assertNotEqual((d / "response 0").read_bytes(), response)
                t.line(b"save")
                t.response_path(d, "")
                self.assertNotIn(b"Saved response", t.expect(rb"(?s)^(.*?\r\n)> ")[1])
                t.line(b"dismiss")
                t.expect(b"Signed response dismissed.")
                menu = t.expect(rb"(?s)^(.*?\r\n)> ")[1]
                self.assertIn(b"[Unlocked]", menu)
                self.assertNotIn(b"Last signed response", menu)
                t.line(b"show")
                t.expect(b"no signed response")
                self.assertEqual(dest.read_bytes(), response)

    def check_cli_sign_interrupts(self, d, store):
        # Interrupt once after password entry, then during cleanup after a
        # successful publication. Test both actual output destinations.
        for output in ("file", "stdout"):
            for published in (False, True):
                dest = d / f"cli-{output}-{published}.json"
                args = ["-o", dest] if output == "file" else []
                with (
                    self.subTest(output=output, published=published),
                    Terminal(self.vault, store, "sign", *args, d / "request") as t,
                ):
                    t.approval(True)
                    t.answer(b"Vault password: ", b"throwaway-test-password")
                    t.expect(rb"\r\n")  # the no-echo password read has finished
                    if published:
                        if output == "stdout":
                            response = t.expect(
                                rb"Response envelope \(copy it into WalletChan\):\r\n([^\r\n]+)\r\n"
                            )[1]
                            dest.write_bytes(response)
                        t.expect(b"Signed. Transaction hash")
                    os.kill(t.vault_pid, signal.SIGTERM)
                    if not published:
                        # No signed envelope on the terminal before the interrupt message.
                        before_exit = t.expect(rb"(?s)(.*?)Interrupted\. ")[1]
                        self.assertNotIn(b'"signedTx"', before_exit)
                    t.finish(0 if published else 130)
                    if published:
                        subprocess.run(
                            [self.tool, "verify", d / "request", dest],
                            check=True,
                            stdout=subprocess.PIPE,
                        )
                    else:
                        self.assertFalse(dest.exists())

    def check_backup_recovery(self, d, store, addr):
        # Restore the cloud archive. Two TUI and two CLI approvals reached
        # history, including the dismissed response. Refusals did not.
        restored = d / "history restore?#"
        arch = d / "cloud backup.lvbackup"
        settings = b'{"maxGas":120000}'
        (store / "config.json").write_bytes(settings)
        with Terminal(self.vault, store, "backup", cwd=d) as t:
            t.backup_path(d, "")
            t.finish(0)
        self.assertFalse(arch.exists())
        with Terminal(self.vault, store, "backup", cwd=d) as t:
            t.backup_path(d, arch)
            t.answer(b"Vault password: ", b"throwaway-test-password")
            t.expect(re.escape(b"1 account(s), 4 signed transaction record(s)"))
            t.finish(0)
        with Terminal(self.vault, store, "backup", arch.name, cwd=d) as t:
            t.expect(b"already exists")
            t.finish(1)
        for command, directory in [("verify-backup", store), ("restore", restored)]:
            with Terminal(self.vault, directory, command, arch) as t:
                t.answer(
                    b"Backup password: ",
                    b"throwaway-test-password",
                )
                t.expect(re.escape(b"1 account(s), 4 signed transaction record(s)"))
                t.finish(0)
        self.assertEqual(
            (restored / "vault.json").read_bytes(), (store / "vault.json").read_bytes()
        )
        self.assertEqual((restored / "config.json").read_bytes(), settings)
        self.assertEqual(arch.stat().st_mode & 0o777, 0o600)
        (store / "config.json").unlink()
        dbfile = restored / "history.sqlite"
        self.assertEqual(dbfile.stat().st_mode & 0o777, 0o600)
        disk = dbfile.read_bytes()
        for plaintext in [
            addr,
            (d / "response 1").read_bytes(),
            json.loads((d / "request").read_bytes())["id"].encode(),
        ]:
            self.assertNotIn(plaintext, disk)
        with contextlib.closing(sqlite3.connect(dbfile)) as db:
            self.assertEqual(db.execute("select count(*) from signed where id>0").fetchone(), (4,))
        restored_in_menu = d / "menu restore"
        with Terminal(self.vault, store, cwd=d) as t:
            t.expect(rb"\[Locked\].*\brestore\b")
            t.menu(b"restore")
            t.expect(re.escape(os.fsencode(f'Current directory: "{d.resolve()}"')))
            t.expect(re.escape(b"Enter paths relative to this directory or use full paths."))
            t.answer(b"Backup file (.lvbackup, Enter to cancel): ", os.fsencode(arch))
            t.answer(b"New vault directory (Enter to cancel): ", os.fsencode(restored_in_menu.name))
            t.expect(re.escape(os.fsencode(f'Restore destination: "{restored_in_menu}"')))
            t.answer(b"Backup password: ", b"throwaway-test-password")
            t.expect(re.escape(b"Restored 1 account(s), 4 signed transaction record(s)"))
            t.expect(b"Type unlock to use the restored vault.")
            t.expect(re.escape(os.fsencode(f'Active vault: "{restored_in_menu.resolve()}"')))
            t.menu(b"accounts")
            t.expect(b"choose unlock first")
            t.menu(b"unlock")
            t.answer(b"Vault password: ", b"throwaway-test-password")
            t.menu(b"accounts")
            t.expect(re.escape(addr))
            t.answer(b"Account number to copy (Enter to go back): ", b"")
            t.menu(b"config")
            t.expect(rb"maxGas +120000 +100000")
            t.answer(b"Setting to change (maxGas or maxFeePerGasGwei; Enter to go back): ", b"")
            for idx, src in [(4, "cli-stdout-True.json"), (2, "response 1")]:
                original = (d / src).read_bytes().strip()
                t.menu(b"history")
                t.expect(rb"#4  Signed")
                t.expect(rb"#2  Signed")
                t.answer(b"Entry number (Enter to go back): ", str(idx).encode())
                t.expect(re.escape(json.loads(original)["result"]["hash"].encode()))
                t.expect(b"Max network fee:")
                prompt = b"Stored response: show | copy | save (Enter to go back): "
                t.answer(prompt, b"copy")
                t.expect(re.escape(b"\x1b]52;c;" + base64.b64encode(original) + b"\x07"))
                t.answer(prompt, b"save")
                t.response_path(d, src)  # A filename collision must keep this entry selected.
                t.expect(b"already exists")
                t.answer(prompt, b"save")
                recovered = d / f"recovered-{idx}.json"
                t.response_path(d, recovered.name)
                t.saved_response(recovered)
                t.answer(prompt, b"")
                t.answer(b"Entry number (Enter to go back): ", b"")
                self.assertEqual(recovered.read_bytes(), original)
            t.menu(b"q")
            t.finish(0)

        # Catch public schema damage before collecting a request. Also keep
        # the final record-time check for a failure introduced during approval.
        corrupt_schema = "create trigger blocked before insert on signed begin select raise(abort, 'write failed'); end"
        with Terminal(self.vault, restored) as t:
            t.menu(b"unlock")
            t.answer(b"Vault password: ", b"throwaway-test-password")
            with contextlib.closing(sqlite3.connect(dbfile)) as db:
                db.execute(corrupt_schema)
            t.menu(b"sign")
            output = t.expect(rb"(?s)^(.*?\r\n)> ")[1]
            self.assertIn(b"unrecognized history database schema", output)
            self.assertNotIn(b"Paste the WalletChan request", output)
            with contextlib.closing(sqlite3.connect(dbfile)) as db:
                db.execute("drop trigger blocked")
            t.line(b"sign")
            t.expect(rb"blank Enter to go back\):\r+\n")
            t.line(self.transfer_request(addr, 5))
            with contextlib.closing(sqlite3.connect(dbfile)) as db:
                db.execute(corrupt_schema)
            t.approval(True)
            output = t.expect(rb"(?s)^(.*?\r\n)> ")[1]
            self.assertIn(b"cannot save signing history", output)
            for marker in (b"signedTx", b"\x1b]52;", b"Last signed response"):
                self.assertNotIn(marker, output)
            t.line(b"quit")
            t.finish(0)

    def check_terminal_interrupts(self, d, store, addr):
        # A partial canonical line terminated by Ctrl-D is not approval,
        # even if it contains the exact challenge for this request.
        with Terminal(self.vault, store) as t:
            t.menu(b"unlock")
            t.answer(b"Vault password: ", b"throwaway-test-password")
            t.paste(self.transfer_request(addr, 3))
            code = t.expect(rb"type the code (\w{4}).*?rejects\): ")[1]
            os.write(t.fd, code + b"\x04")
            t.finish(130)

        for stop in (
            "menu EOF",
            "menu signal",
            "password EOF",
            "password signal",
            "paste signal",
            "paste tail EOF",
        ):
            with self.subTest(stop=stop), Terminal(self.vault, store) as t:
                t.menu(b"unlock")
                t.answer(b"Vault password: ", b"throwaway-test-password")
                if stop.startswith("password"):
                    t.menu(b"export")
                    t.answer(b"Account number to export (Enter to go back): ", b"1")
                    t.answer(b"Export format [localvault] or v3: ", b"")
                    t.answer(
                        b"New encrypted export file (relative or absolute, Enter to go back): ",
                        os.fsencode(d / "cancelled"),
                    )
                    t.expect(b"Confirm vault password to export this key: ")
                    self.assertFalse(termios.tcgetattr(t.slave)[3] & termios.ECHO)
                elif stop.startswith("paste"):
                    t.menu(b"sign")
                    t.expect(rb"blank Enter to go back\):\r+\n")
                    if stop == "paste tail EOF":
                        t.line(b"{}")
                        t.expect(rb"\{\}")
                else:
                    t.expect(rb"\r\n> ")
                if stop.endswith("EOF"):
                    os.write(t.fd, b"\x04")
                else:
                    os.kill(t.vault_pid, signal.SIGTERM)
                t.delayed_tail()
                t.finish(130)
                with (store / "vault.lock").open() as lock:
                    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                self.assertFalse((d / "cancelled").exists())


if __name__ == "__main__":
    unittest.main()
