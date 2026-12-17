"""Run with python3 tests/tui_pty.py from vault/. Uses a throwaway vault."""

import base64
import contextlib
import fcntl
import json
import os
import pty
import re
import select
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
import termios
import time
import unittest
from pathlib import Path
from unittest.mock import patch

VERIFY_PROMPT = b"Vault file to verify (Enter to go back): "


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
        if command == "verify":
            argv = [binary, command, store, *args]
        elif command == "history":
            argv = [binary, command, "clear", "-vault", store, *args]
        elif store is None:
            argv = [binary, command, *args]
        else:
            argv = [binary, command, "-vault", store, *args]
        self.proc = subprocess.Popen(
            ["/bin/sh", "-c", driver, "vault-test", *argv],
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
        cls.vault = binaries / "svault"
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
            [self.vault, command, "-vault", "store", *args],
            cwd=directory,
            start_new_session=True,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            check=False,
        )
        self.assertEqual(result.returncode, 1)
        self.assertNotIn(b"controlling terminal", result.stderr)
        self.assertIn(message, result.stderr.decode())

    def test_native_host_session(self):
        with tempfile.TemporaryDirectory(prefix="sv-", dir="/tmp") as tmp:
            store = Path(tmp) / "vault.lvault"
            with (
                patch.dict(os.environ, XDG_RUNTIME_DIR=tmp),
                Terminal(self.vault, store) as t,
                subprocess.Popen(
                    [self.vault, "chrome-extension://" + "a" * 32 + "/"],
                    stdin=subprocess.PIPE,
                    stdout=subprocess.PIPE,
                ) as host,
            ):

                def send(body):
                    host.stdin.write(len(body).to_bytes(4, sys.byteorder) + body)
                    host.stdin.flush()

                def receive():
                    if not select.select([host.stdout], [], [], 10)[0]:
                        self.fail("native host did not respond")
                    header = host.stdout.read(4)
                    self.assertEqual(len(header), 4)
                    size = int.from_bytes(header, sys.byteorder)
                    self.assertTrue(0 < size <= 32768)
                    return json.loads(host.stdout.read(size))

                ping = b'{"v":1,"id":"p","method":"ping"}'
                accounts = b'{"v":1,"id":"a","method":"getAccounts"}'
                send(ping)
                self.assertEqual(receive()["error"]["code"], "unavailable")
                t.menu(b"unlock")
                for prompt in [b"New vault password: ", b"Repeat vault password: "]:
                    t.answer(prompt, b"throwaway-test-password")
                t.menu(b"new")
                address = t.expect(rb"New account: (0x[0-9A-Fa-f]{40})")[1]
                t.menu(b"listen on")
                t.expect(rb"Browser listening is on.*?\r\n> ")
                send(b'{"v":1,"id":"bad","method":"signTransaction","params":{}}')
                self.assertEqual(receive()["error"]["code"], "invalid")
                send(accounts)
                t.expect(rb"Browser request waiting.*?\r\n> ")
                send(ping)
                self.assertEqual(receive(), {"v": 1, "id": "p", "result": {"ready": True}})
                t.line(b"requests")
                t.approval(True)
                self.assertEqual(receive()["result"]["accounts"], [address.decode()])
                send(accounts)
                self.assertEqual(receive()["result"]["accounts"], [address.decode()])
                t.expect(rb"\r\n> ")
                tx = self.transfer_request(address)
                send(tx)
                t.expect(rb"Browser request waiting.*?\r\n> ")
                t.line(b"requests")
                t.approval(False)
                self.assertEqual(receive()["error"]["code"], "rejected")
                t.expect(rb"\r\n> ")
                send(tx)
                t.expect(rb"Browser request waiting.*?\r\n> ")
                t.line(b"requests")
                t.approval(True)
                signed = receive()
                self.assertEqual(signed["id"], json.loads(tx)["id"])
                self.assertIn("signedTx", signed["result"])
                t.menu(b"listen off")
                t.expect(b"Browser listening is off")
                send(ping)
                self.assertEqual(receive()["error"]["code"], "unavailable")
                t.menu(b"listen on")
                t.expect(rb"Browser listening is on.*?\r\n> ")
                send(tx)
                t.expect(rb"Browser request waiting.*?\r\n> ")
                t.line(b"lock")
                self.assertEqual(receive()["error"]["code"], "unavailable")
                t.menu(b"unlock")
                t.answer(b"Vault password: ", b"throwaway-test-password")
                t.menu(b"listen on")
                t.expect(rb"Browser listening is on.*?\r\n> ")
                send(accounts)
                t.expect(rb"Browser request waiting.*?\r\n> ")
                t.line(b"requests")
                t.approval(False)
                self.assertEqual(receive()["error"]["code"], "rejected")
                send(accounts)
                self.assertEqual(receive()["error"]["code"], "rejected")
                t.menu(b"quit")
                t.finish(0)
                host.stdin.close()
                self.assertEqual(host.wait(timeout=5), 0)

    def test_cli_usage_errors(self):
        for args, diagnostic in [
            (["sign", "--vault"], "flag needs an argument"),
            (["verify", "--invalid"], "flag provided but not defined"),
            (["version", "--invalid"], "flag provided but not defined"),
        ]:
            with self.subTest(args=args):
                result = subprocess.run(
                    [self.vault, *args], capture_output=True, text=True, check=False
                )
                self.assertEqual(result.returncode, 2)
                self.assertEqual(result.stderr.count(diagnostic), 1)
                self.assertIn(f"Usage: svault {args[0]}", result.stderr)

    def test_source_run_follow_up(self):
        with tempfile.TemporaryDirectory() as tmp:
            vault = Path(tmp).resolve() / "test vault's keys"
            result = subprocess.run(
                ["go", "run", ".", "accounts", "-vault", vault],
                capture_output=True,
                text=True,
                check=True,
            )
            args = shlex.split(result.stderr.split("Create one with ", 1)[1])
            self.assertEqual(args[:2], ["go", "-C"])
            self.assertEqual(args[-5:], ["run", ".", "new", "-vault", str(vault)])
            # The source-run process has exited. Run its suggested command
            # in help mode from another directory, without creating a vault.
            reopened = subprocess.run(
                [*args, "--help"], cwd=tmp, capture_output=True, text=True, check=False
            )
            self.assertEqual(reopened.returncode, 0, reopened.stderr)
            self.assertIn("Usage: svault new", reopened.stderr)

    def test_cli_errors_before_terminal(self):
        with tempfile.TemporaryDirectory() as tmp:
            d = Path(tmp)
            address = "0x" + "12" * 20
            (d / "request").write_bytes(self.transfer_request(address))
            (d / "junk").write_text("{}")
            (d / "file").touch()
            for command, args, message in [
                ("import", ["q"], "no such file"),
                ("import", ["junk"], "EOF"),
                ("export", [address, "out/"], "filename"),
                ("export", [address, "missing/out"], "missing"),
                ("sign", ["-o", "missing/out", "request"], "missing"),
                ("sign", ["request"], "no such file"),
                ("sign", ["bad-request"], "bad-request"),
            ]:
                with self.subTest(command=command, args=args):
                    self.assert_error_before_prompt(d, command, args, message)
            self.assertFalse((d / "store").exists())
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
                    (b".", b"filename"),
                    (os.fsencode(f'"{long_file}"'), b"header"),
                    (os.fsencode(f"'{long_file}'"), b"header"),
                    (b"nightly\\ ", b"header"),
                    (b"other.json", b"header"),
                    (b"partial.lvbackup", b"header"),
                    (b"", None),
                ]:
                    with self.subTest(path=path):
                        t.menu(b"verify")
                        t.expect(re.escape(os.fsencode(f'Current directory: "{d}"')))
                        t.answer(VERIFY_PROMPT, path)
                        output = t.expect(rb"(?s)^(.*?)\[Locked\]")[1]
                        self.assertNotIn(b"Vault password:", output)
                        if message is None:
                            self.assertNotIn(b"Error:", output)
                        else:
                            self.assertIn(message, output)
                t.menu(b"q")
                t.finish(0)

    def test_quit_after_creating_empty_vault(self):
        with tempfile.TemporaryDirectory() as tmp:
            d = Path(tmp).resolve()
            config = d / ("Library/Application Support" if sys.platform == "darwin" else ".config")
            env = {
                "HOME": str(d),
                "XDG_CONFIG_HOME": "",
                "SVAULT_FILE": "",
                "LOCALVAULT_FILE": "",
                "LOCALVAULT_KEYSTORE": "",
            }
            pw = b"throwaway vault password"
            for arg, path in (
                (None, config / "StealthVault/personal.lvault"),
                ("vault", d / "vault"),
            ):
                with self.subTest(arg=arg), patch.dict(os.environ, env):
                    with Terminal(self.vault, arg, cwd=d) as t:
                        creating = re.escape(os.fsencode(f'Creating new vault: "{path}"'))
                        active = re.escape(os.fsencode(f'Active vault: "{path}"'))
                        t.expect(creating)
                        t.menu(b"unlock")
                        t.answer(b"New vault password: ", pw)
                        t.answer(b"Repeat vault password: ", b"mismatch")
                        t.expect(b"passwords do not match")
                        t.expect(creating)
                        self.assertFalse(path.exists())
                        t.menu(b"unlock")
                        t.answer(b"New vault password: ", pw)
                        t.answer(b"Repeat vault password: ", pw)
                        t.expect(active)
                        self.assertTrue(path.is_file())
                        t.menu(b"q")
                        t.finish(0)
                    if arg is None:
                        legacy = config / "LocalVault/personal.lvault"
                        self.assertFalse(legacy.parent.exists())
                        legacy.parent.mkdir()
                        path.rename(legacy)
                        encrypted = legacy.read_bytes()
                    with Terminal(self.vault, arg, cwd=d) as t:
                        t.expect(active)
                        if arg is None:
                            self.assertFalse(legacy.exists())
                            self.assertEqual(path.read_bytes(), encrypted)
                        t.menu(b"unlock")
                        t.answer(b"Vault password: ", pw)
                        t.expect(b"Choose new or import to add the first account")
                        t.menu(b"q")
                        t.finish(0)
                    with Terminal(self.vault, path, "verify") as t:
                        t.answer(b"Vault password: ", pw)
                        t.expect(b"0 accounts, 0 transaction records")
                        t.finish(0)

    def test_retry_after_failed_first_save(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "vault"
            pw = b"throwaway vault password"
            with Terminal(self.vault, path) as t:
                t.menu(b"unlock")
                t.answer(b"New vault password: ", pw)
                t.expect(b"Repeat vault password: ")
                # Occupy the reserved path just before the TUI publishes its first snapshot.
                path.write_bytes(b"existing file")
                t.line(pw)
                t.expect(rb"Error: [^\r\n]*file exists")
                t.expect(rb"\[Locked\]")
                self.assertEqual(path.read_bytes(), b"existing file")

                path.unlink()
                t.menu(b"unlock")
                t.answer(b"New vault password: ", pw)
                t.answer(b"Repeat vault password: ", pw)
                t.expect(rb"\[Unlocked\]")
                t.menu(b"q")
                t.finish(0)
            with Terminal(self.vault, path, "verify") as t:
                t.answer(b"Vault password: ", pw)
                t.expect(b"0 accounts, 0 transaction records")
                t.finish(0)

    def test_cli_publication(self):
        with tempfile.TemporaryDirectory() as tmp, contextlib.ExitStack() as resources:
            d = Path(tmp).resolve()
            vault, tool, store = self.vault, self.tool, d / "store"
            pw = b"throwaway CLI passphrase"
            with Terminal(vault, store, "new") as t:
                self.assertNotIn(
                    b"Choose new or import", t.expect(rb"(?s)^(.*?)New vault password: ")[1]
                )
                t.line(pw)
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
                    t.answer(b"Vault password: ", pw)
                    if mode == "file":
                        dest.write_bytes(b"existing output")
                    t.approval(True)
                    req_id = json.loads(req.read_bytes())["id"].encode()
                    msg = t.expect(
                        rb"signed request "
                        + re.escape(req_id)
                        + rb" \(transaction (0x[0-9a-f]{64})\).*?Open Transaction history in the unlocked TUI"
                    )
                    stored.append((req, msg[1]))
                    t.finish(1)
            self.assertEqual(dest.read_bytes(), b"existing output")

            copy = d / "renamed publication copy.lvault"
            shutil.copyfile(store, copy)
            with Terminal(vault, copy, cwd=d) as t:
                t.menu(b"unlock")
                t.answer(b"Vault password: ", pw)
                for index, (req, tx_hash) in enumerate(stored, 1):
                    t.menu(b"history")
                    self.assertNotIn(b"#3  Signed", t.expect(rb"(?s)^.*?#2  Signed")[0])
                    entry_prompt = b"Entry number or clear (Enter to go back): "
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
                    t.answer(b"Entry number or clear (Enter to go back): ", b"")
                    subprocess.run(
                        [tool, "verify", req, recovered], check=True, stdout=subprocess.PIPE
                    )
                t.menu(b"quit")
                t.finish(0)

    def test_copy_keeps_exact_responses_and_session_message(self):
        fixture = Path("internal/keystore/testdata/snapshot-v1.hex")
        vector = json.loads(Path("internal/stealth/testdata/sdk_vectors.json").read_text())[
            "vectors"
        ][0]
        addr = "0x7E5F4552091A69125d5DfCb7b8C2659029395Bdf"
        pw = b"format vector"
        with tempfile.TemporaryDirectory() as temp:
            d = Path(temp).resolve()
            vault = d / "portable.lvault"
            vault.write_bytes(bytes.fromhex(fixture.read_text()))
            req = d / "request"
            req.write_bytes(self.transfer_request(addr))
            for mode in ("file", "stdout"):
                destination = d / mode
                args = ["-o", destination] if mode == "file" else []
                with contextlib.ExitStack() as stack:
                    stdout = (
                        stack.enter_context(destination.open("xb")) if mode == "stdout" else None
                    )
                    with Terminal(self.vault, vault, "sign", *args, req, stdout=stdout) as t:
                        t.answer(b"Vault password: ", pw)
                        t.approval(True)
                        t.finish(0)
            expected = (d / "file").read_bytes()
            self.assertEqual((d / "stdout").read_bytes(), expected)
            self.assertTrue(expected.endswith(b"}"))
            result = subprocess.run(
                [self.vault, "inspect", req],
                env={**os.environ, "SVAULT_FILE": str(vault)},
                capture_output=True,
                check=True,
                start_new_session=True,
            )
            self.assertIn(b"built-in defaults", result.stdout)
            with Terminal(self.vault, vault, "inspect", req) as t:
                t.answer(b"Vault password: ", pw)
                t.expect(b"41 gwei")
                t.finish(0)

            copy = d / "renamed vault.lvault"
            shutil.copyfile(vault, copy)
            old = copy.read_bytes()
            with Terminal(self.vault, copy, cwd=d) as t:
                t.menu(b"unlock")
                t.answer(b"Vault password: ", pw)
                t.menu(b"history")
                page = b"Entry number or clear (Enter to go back): "
                detail = b"Stored response: show | copy | save (Enter to go back): "
                t.answer(page, b"2")
                t.answer(detail, b"copy")
                t.expect(re.escape(b"\x1b]52;c;" + base64.b64encode(expected) + b"\x07"))
                t.answer(detail, b"save")
                recovered = d / "recovered"
                t.response_path(d, recovered)
                t.saved_response(recovered)
                self.assertEqual(recovered.read_bytes(), expected)
                t.answer(detail, b"")
                t.answer(page, b"")

                t.menu(b"stealth")
                t.answer(b"Stealth: init | show | scan (Enter to go back): ", b"scan")
                t.expect(rb"blank Enter to go back\):\r+\n")
                ann = {
                    "stealthAddress": vector["stealthAddress"],
                    "ephemeralPubKey": vector["ephemeralPublicKey"],
                    "viewTag": int(vector["viewTag"], 16),
                }
                t.line(
                    json.dumps(
                        {
                            "v": 1,
                            "id": "scan",
                            "method": "stealthScan",
                            "params": {"chainId": 11155111, "announcements": [ann]},
                        }
                    ).encode()
                )
                t.expect(b"Matching addresses     1")
                t.answer(b"Press Enter to go back, or type copy to copy the response again: ", b"")
                message = {
                    "v": 1,
                    "id": "msg",
                    "method": "personal_sign",
                    "params": {
                        "chainId": 11155111,
                        "from": vector["stealthAddress"],
                        "stealth": {
                            "account": addr,
                            "ephemeralPubKey": vector["ephemeralPublicKey"],
                        },
                        "message": "0x616263",
                    },
                }
                t.paste(json.dumps(message).encode())
                t.approval(True)
                t.expect(b"Message signed")
                self.assertEqual(copy.read_bytes(), old)
                t.menu(b"history")
                t.answer(page, b"clear")
                t.answer(b"all (Enter to cancel): ", b"all")
                t.approval(True)
                t.expect(b"Transaction history is empty")
                t.answer(page, b"")
                t.menu(b"show")
                msg = t.expect(rb'(\{"id":"msg"[^\r\n]+\})\r\n')[1]
                t.menu(b"copy")
                t.expect(re.escape(b"\x1b]52;c;" + base64.b64encode(msg) + b"\x07"))
                t.menu(b"save")
                t.response_path(d, d / "message")
                t.saved_response(d / "message")
                self.assertEqual((d / "message").read_bytes(), msg)
                t.menu(b"q")
                t.finish(0)
            self.assertEqual(vault.read_bytes(), old)
            with Terminal(self.vault, copy, "verify") as t:
                t.answer(b"Vault password: ", pw)
                t.expect(b"0 transaction records")
                t.finish(0)

            withdrawal = json.loads(self.transfer_request(addr, 1, sender=vector["stealthAddress"]))
            withdrawal["params"]["stealth"] = message["params"]["stealth"]
            req = d / "withdrawal-request.json"
            req.write_text(json.dumps(withdrawal))
            delivered = d / "withdrawal.json"
            with Terminal(self.vault, copy, "sign", "-o", delivered, req) as t:
                t.answer(b"Vault password: ", pw)
                t.approval(True)
                t.finish(0)
            after = d / "after-withdrawal.lvault"
            shutil.copyfile(copy, after)
            with Terminal(self.vault, after, "verify") as t:
                t.answer(b"Vault password: ", pw)
                t.expect(b"1 transaction records")
                t.finish(0)
            recovered = d / "withdrawal-recovered.json"
            with Terminal(self.vault, after, cwd=d) as t:
                t.menu(b"unlock")
                t.answer(b"Vault password: ", pw)
                t.menu(b"history")
                t.answer(page, b"3")
                t.answer(detail, b"save")
                t.response_path(d, recovered)
                t.saved_response(recovered)
                t.answer(detail, b"")
                t.answer(page, b"")
                t.menu(b"q")
                t.finish(0)
            self.assertEqual(delivered.read_bytes(), recovered.read_bytes())
            decoded = subprocess.check_output([self.tool, "verify", req, recovered])
            self.assertIn(vector["stealthAddress"].lower().encode(), decoded.lower())

    def test_concurrent_limit_updates(self):
        with tempfile.TemporaryDirectory() as tmp:
            limits = Path(tmp) / "fresh" / "nested" / "limits"
            with Terminal(self.vault, limits) as a, Terminal(self.vault, limits) as b:
                pw = b"temporary passphrase"
                a.menu(b"unlock")
                a.expect(b"New vault password: ")
                self.assert_busy(limits)
                b.menu(b"unlock")
                b.expect(b"Vault is in use")
                a.line(pw)
                a.answer(b"Repeat vault password: ", pw)
                a.menu(b"new")
                a.expect(b"New account")
                a.review_limit(b"maxGas", b"200000")
                a.approval(True)
                a.expect(b"Saved ")
                a.menu(b"lock")
                a.expect(rb"\[Locked\]")
                b.menu(b"unlock")
                b.answer(b"Vault password: ", pw)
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
                os.write(t.fd, request)
                t.expect(re.escape(request))
                t.line(b"")
                t.expect(b"Scan complete")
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

    def test_history_clear_keeps_older_page(self):
        fixture = Path("internal/keystore/testdata/snapshot-v1.hex")
        addr = "0x7E5F4552091A69125d5DfCb7b8C2659029395Bdf"
        with tempfile.TemporaryDirectory() as temp:
            vault = Path(temp) / "paging.lvault"
            vault.write_bytes(bytes.fromhex(fixture.read_text()))
            with Terminal(self.vault, vault) as t:
                t.menu(b"unlock")
                t.answer(b"Vault password: ", b"format vector")
                for nonce in range(11):
                    t.paste(self.transfer_request(addr, nonce))
                    t.approval(True)
                    t.expect(b"Signed request")
                t.menu(b"history")
                t.answer(b"Entry number, next or clear (Enter to go back): ", b"next")
                page = b"Entry number or clear (Enter to go back): "
                scope = b"all (Enter to cancel): "
                for choice in (b"", b"30d", b"all", b"custom"):
                    t.answer(page, b"clear")
                    t.answer(scope, choice)
                    if choice == b"all":
                        t.approval(False)
                    if choice == b"custom":
                        days = b"Number of days (Enter to cancel): "
                        t.answer(days, b"oops")
                        t.expect(b"positive whole number")
                        t.answer(days, b"")
                    transcript = t.expect(rb"(?s)^(.*?)#1  Signed")[1]
                    self.assertNotIn(b"#11  Signed", transcript)
                t.answer(page, b"")
                t.menu(b"quit")
                t.finish(0)

    @unittest.skipIf(os.geteuid() == 0, "root can replace a read-only file")
    def test_readonly_copy_refuses_before_confirmation(self):
        fixture = Path("internal/keystore/testdata/recorded-ceilings.hex")
        with tempfile.TemporaryDirectory() as temp:
            vault = Path(temp) / "readonly.lvault"
            original = bytes.fromhex(fixture.read_text())
            vault.write_bytes(original)
            vault.chmod(0o444)
            for command, args in (("history", ["-all"]), ("config", ["set", "maxGas", "150000"])):
                with (
                    self.subTest(command=command),
                    Terminal(self.vault, vault, command, *args) as t,
                ):
                    t.answer(b"Vault password: ", b"format vector")
                    self.assertNotIn(b"type the code", t.expect(rb"(?s)^(.*?)is read-only")[1])
                    t.finish(1)
            self.assertEqual(vault.read_bytes(), original)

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
                t.expect(b"choose unlock first")
                t.menu(b'{"v":1}')
                t.expect(b"Error: choose sign first, then paste the request")
                t.menu(b"x" * 600)
                t.expect(b"Error: choose sign first, then paste the request")
                t.menu(b"unlock")
                for prompt in [b"New vault password: ", b"Repeat vault password: "]:
                    t.expect(prompt)
                    t.line(b"throwaway-test-password")
                setup = t.expect(rb"(?s)^(.*?)\r\n> ")[1]
                self.assertIn(b"[Unlocked]  new | import", setup)
                self.assertNotIn(b"history", setup)
                t.line(b"config")
                t.expect(b"choose new or import")
                t.menu(b"new")
                addr = t.expect(rb"New account: (0x[0-9A-Fa-f]{40})")[1]
                t.menu(b"history")
                t.expect(b"Transaction history is empty")
                t.answer(b"Entry number or clear (Enter to go back): ", b"")
                early = d / "first copy.lvault"
                shutil.copyfile(store, early)
                for target in (store, early):
                    t.menu(b"verify")
                    t.answer(VERIFY_PROMPT, os.fsencode(target))
                    t.answer(b"Vault password: ", b"throwaway-test-password")
                    t.expect(b"Verified ")
                self.assert_busy(store)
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
                t.expect(re.escape(b"Change maxGas from 300000 to 30000 (recommended: 300000)."))
                t.approval(True)
                t.expect(b"Saved ")
                # A request above the limit is still reviewed in full, then
                # refused without asking for an approval code.
                t.paste(self.transfer_request(addr, 2, gas=40000))
                t.expect(b"Error: unsupported request: gas limit 40000")
                self.assertNotIn(b"type the code", t.buffer)
                t.menu(b"config")
                t.expect(rb"Limits stored in")
                t.answer(
                    b"Setting to change (maxGas or maxFeePerGasGwei; Enter to go back): ", b"maxGas"
                )
                t.answer(b"New maxGas: ", b"500000")
                t.expect(b"WARNING: maxGas is above the recommended 300000")
                t.approval(False)
                t.expect(b"Error: rejected by user; limits unchanged")
                t.menu(b"lock")
                t.expect(rb"\[Locked\]")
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

            # Both commands use the saved maxGas limit after reopening.
            for command in ("inspect", "sign"):
                with self.subTest(command=command), Terminal(vault, store, command) as t:
                    t.expect(rb"Paste the request envelope and press Enter:\r+\n")
                    t.line(self.transfer_request(addr, gas=40000))
                    t.answer(b"Vault password: ", b"throwaway-test-password")
                    t.expect(b"maxGas limit of 30000")
                    t.finish(3)

            self.check_cli_sign_interrupts(d, store)

            self.check_copy_recovery(d, store)

            self.check_terminal_interrupts(d, store, addr)

            with Terminal(vault, d / "restore") as t:
                t.menu(b"unlock")
                for prompt in [b"New vault password: ", b"Repeat vault password: "]:
                    t.answer(prompt, b"throwaway-restore")
                t.menu(b"import")
                t.answer(b"Single-key export file (Enter to go back): ", backup)
                t.answer(b"Key export password: ", b"throwaway-backup")
                t.expect(b"Imported " + addr)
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
            response = t.expect(
                rb"Paste this response into StealthVault Wallet:\r\n([^\r\n]+)\r\n"
            )[1]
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
                    t.answer(b"Vault password: ", b"throwaway-test-password")
                    if published:
                        t.approval(True)
                        if output == "stdout":
                            response = t.expect(
                                rb"Response envelope \(copy it into StealthVault Wallet\):\r\n([^\r\n]+)\r\n"
                            )[1]
                            dest.write_bytes(response)
                        t.expect(b"Signed. Transaction hash")
                    else:
                        t.expect(rb"type the code (\w{4})")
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

    def assert_busy(self, store):
        for command in (
            ["accounts", "-vault", store],
            ["verify", store],
            ["sign", "-vault", store],
        ):
            result = subprocess.run(
                [self.vault, *command], capture_output=True, start_new_session=True, check=False
            )
            self.assertEqual(result.returncode, 1)
            self.assertIn(b"Vault is in use", result.stderr)

    def check_copy_recovery(self, d, store):
        copy = d / "recovered snapshot.lvault"
        shutil.copyfile(store, copy)
        original = copy.read_bytes()
        pw = b"throwaway-test-password"
        with Terminal(self.vault, copy, "verify") as t:
            t.answer(b"Vault password: ", pw)
            t.expect(b"Verified ")
            t.finish(0)
        self.assertEqual(copy.read_bytes(), original)
        with Terminal(self.vault, copy, "history", "-older-than", "30d") as t:
            t.answer(b"Vault password: ", pw)
            t.expect(b"To remove: 0")
            t.finish(0)
        self.assertEqual(copy.read_bytes(), original)
        with Terminal(self.vault, copy, cwd=d) as t:
            t.menu(b"unlock")
            t.answer(b"Vault password: ", pw)
            t.menu(b"history")
            t.answer(b"Entry number or clear (Enter to go back): ", b"2")
            prompt = b"Stored response: show | copy | save (Enter to go back): "
            t.answer(prompt, b"save")
            dest = d / "recovered response"
            t.response_path(d, dest)
            t.saved_response(dest)
            self.assertEqual(dest.read_bytes(), (d / "response 1").read_bytes())
            t.answer(prompt, b"")
            t.answer(b"Entry number or clear (Enter to go back): ", b"clear")
            t.answer(
                b"Clear Transaction history: 30d | 90d | 365d | custom | all (Enter to cancel): ",
                b"all",
            )
            t.approval(True)
            t.expect(b"Transaction history is empty")
            t.answer(b"Entry number or clear (Enter to go back): ", b"")
            t.menu(b"q")
            t.finish(0)
        self.assertEqual(store.read_bytes(), original)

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
                with Terminal(self.vault, store, "accounts") as check:
                    check.expect(b"Vault password: ")
                    os.kill(check.vault_pid, signal.SIGTERM)
                    check.finish(130)
                self.assertFalse((d / "cancelled").exists())


if __name__ == "__main__":
    unittest.main()
