"""Hold a disposable vault open for the Chromium release pairing test."""

import os
import secrets
import sys
from pathlib import Path

from tui_pty import Terminal


def main():
    store = Path(os.environ["XDG_RUNTIME_DIR"]) / "browser-test.lvault"
    with Terminal(sys.argv[1], store) as terminal:
        password = secrets.token_urlsafe(24).encode("ascii")
        terminal.menu(b"unlock")
        terminal.answer(b"New vault password: ", password)
        terminal.answer(b"Repeat vault password: ", password)
        terminal.menu(b"new")
        address = terminal.expect(rb"New account: (0x[0-9A-Fa-f]{40})")[1]
        terminal.menu(b"listen on")
        terminal.expect(rb"Browser listening is on.*?\r\n> ")
        print(address.decode(), flush=True)
        for command in sys.stdin:
            if command.strip() != "share":
                raise ValueError("unexpected test command")
            terminal.expect(rb"Browser request waiting.*?\r\n> ")
            terminal.line(b"requests")
            terminal.approval(True)


if __name__ == "__main__":
    main()
