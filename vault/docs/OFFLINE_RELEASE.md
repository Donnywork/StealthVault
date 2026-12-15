# Desktop offline release check

Run this check for each macOS, Windows and Linux release candidate and after a Wails or system webview upgrade. Use a dedicated desktop session with a disposable Sepolia vault and the StealthVault Wallet extension. Close other copies of StealthVault first. The observer follows the vault, newly launched native hosts and newly launched system webview helpers, including macOS XPC helpers that have an independent parent. Keep other webview apps closed so their helpers cannot be attributed to this run.

## Run the candidate

1. Start in `vault/`. Run `make release-gui`, or unpack the exact candidate artifact you intend to ship. On Windows use the GUI `.exe`. Install the matching wallet extension in a disposable browser profile. For the normal release ZIP, unlock the desktop with Browser wallet On and request accounts from Chrome. First use must reach the account-sharing review directly. In a disposable profile, upgrade a stable-ID 0.1.1 wallet in its original folder with Chrome closed. Reopen it and verify the existing account and desktop connection. Keep a folder-ID 0.1.0 installation in a separate profile.
2. Launch the candidate under the observer. On macOS and Linux use the first command below. On Windows use the second from PowerShell, adjusting the architecture or artifact path as needed. Choose an isolated test vault using `SVAULT_FILE`. The observer needs Python 3 and the OS tools listed below.

   ```sh
   python3 tests/offline_sockets.py "dist/$(go env GOOS)-$(go env GOARCH)/svault"
   ```

   ```powershell
   python tests/offline_sockets.py ".\dist\windows-amd64\svault.exe"
   ```

3. Unlock, open **Browser wallet**, and confirm that the switch is On. From the extension, request an account and then a test transaction. Compare the decoded amount, network and recipient in the vault before approving. Confirm that the wallet receives the signature and the same transaction appears in the vault's **History**. Broadcasting is optional.
4. Open **Settings**, lock the vault and quit the application normally. Record the observer's final line and exit status. A release check passes when the entire flow succeeds and the observer reports samples with webview helpers and zero observed IP sockets.

| System | Process and socket tools |
| --- | --- |
| macOS | `ps`, `lsof -nP -i` |
| Linux | `/proc`, `ss -ntuap` from iproute2 |
| Windows | `tasklist`, `netstat -ano` |

The observer first binds a temporary local UDP socket in its own process to check that the OS reports its owner. It closes that socket before launching the vault. During the run it checks IPv4 and IPv6, including loopback, listeners and unconnected UDP. The extension's Chrome process may contact Sepolia independently. A vault or webview socket fails the run even if the destination is local. An unavailable tool, missing helper, or failed desktop process also fails the run. Socket sampling can miss connections shorter than a sample interval.

## Record the result

Attach one row per OS to the release record. Record only the build digest, versions, workflow outcome and observer summary. Use “pending” for platforms or steps that still need verification.

| OS and webview version | Candidate SHA-256 | Unlock, sign, History, Settings, lock | Webview helpers and samples | Result |
| --- | --- | --- | --- | --- |
| macOS | | | | pending |
| Linux | | | | pending |
| Windows | | | | pending |

The existing Vault CI job runs `make test-window` with the same observer. It runs a production-tagged native window with a disposable fixture vault and tests the local relay approval lifecycle. A release record covers the packaged binary, the real extension and a user's approval gesture.
