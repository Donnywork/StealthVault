# Sepolia release acceptance · December 4, 2026

The public desktop prerelease and a local macOS arm64 candidate were tested using ordinary Google Chrome. Both runs used disposable Sepolia funds and Circle’s official test USDC contract. The candidate was packaged with the release build and its SHA-256 checksum and ad-hoc signature were verified. Its version was 0.1.1 for local testing. [Public 0.1.0 downloads](https://github.com/Donnywork/StealthVault/releases/tag/vault-v0.1.0)

## What happened on the public release

| Action | Observed result |
| --- | --- |
| Download and install | The downloaded desktop and Chrome ZIP opened in a new profile. The desktop supported registration for a selected unpacked extension ID. First-use native permission recovery and onboarding friction prompted the candidate changes below. |
| Register a recipient | The vault refused a proposed 465,905 gas under the 300,000 default. The tester changed the disposable vault’s ceiling to 500,000 and retried. Registration used 461,078 gas. [Receipt](https://sepolia.etherscan.io/tx/0x991465d27e2ea263f5fdd5c961ca3cd1a13bfe8df246a14bae9edbb0cb4da1a4) |
| Send 10 test USDC | After a declined first request, one payment required three desktop approvals. The payer sent 0.0002 ETH for a later withdrawal, transferred the USDC and posted the notice. [Funding](https://sepolia.etherscan.io/tx/0xc5008a18f84cfde3cef7f9729f9485e2b867c6399549e9ed29cce4d8816f1841) · [USDC](https://sepolia.etherscan.io/tx/0x5699d0f6bdbbeed2521b836af9159c3140c49862c4ea6db82da3b94e32c6dc13) · [Notice](https://sepolia.etherscan.io/tx/0xf6581edc59cc36777772de956aa29f7a0f65f4dcd2ea6459af2e6fc1afedf4a3) |
| Find and spend | The desktop matched the finalized announcement when searching from its receipt block. The wallet showed the incoming USDC and the public-address linkage warning. Returning all 10 USDC to the disposable funding account used 43,088 gas at 517,741 wei per gas. The one-time address retained 0.000199977691575792 ETH. [Withdrawal](https://sepolia.etherscan.io/tx/0xd5ac549f084a10fa38e718b0f6fe82cb3297a601961bcd232f91094d3801fc3d) |
| Back up and restore | The system file picker saved an encrypted backup with matching bytes. A separately restored file opened on the same Mac with the original password and contained the same account and private-payment profile. |

## What changed on the candidate

- **First installation.** A second, empty Chrome profile started directly with the desktop account. After Chrome’s first native permission grant, the wallet’s restart action reopened setup. The wallet showed its extension ID, the desktop enrolled that ID, and the tester selected one account. The wallet accepted a password and opened Home with that account. Home’s explorer and ordinary Send action both selected Ethereum Sepolia. Private send led to the RPC setup page on this unconfigured profile.
- **One approval.** The tester declined a complete plan, then approved a new review for 1 test USDC and 0.0003 ETH for the recipient’s fees. The desktop showed a combined maximum network fee of 0.0005345115857038 ETH. Chrome completed all three steps without another click. The transactions succeeded in consecutive blocks 12,273,546–548. The steps can still partially complete if a later transaction fails. [Funding](https://sepolia.etherscan.io/tx/0xab86252277e3fbc9df07d44bd70db163eb79ee69227e5ef16cf6bec154b7acce) · [USDC](https://sepolia.etherscan.io/tx/0xaf368161fda2edf5c3f827cdcb94ec56b68ea9c700411685082de01beef187a4) · [Notice](https://sepolia.etherscan.io/tx/0xfce1052127e1fbde9377139493136fde4750095c7e0f081a01a91bfae7af6a77)
- **Browser discovery with the desktop locked.** After the second notice finalized, a previously authorized browser resumed scanning. Activity showed **Received USDC +1 USDC**, the second transfer hash above, and its exact recipient `0xf7049A97c658B6dE155e258278b1Bd4EA6dDB4bC`. The first pass found two private addresses. The wallet showed a seven-day window from block 12,273,629 down to 12,227,605.
- **Full seven-day scan and revocation.** The free-tier endpoint accepted ten-block log ranges. An earlier build hit HTTP 429 with its cursor saved at 12,269,564. The paced build resumed from that cursor and covered the remaining 41,960 blocks in about 29 minutes with the desktop locked. The next incremental scan started at 12,273,565 and caught up through finalized block 12,273,761. After the tester turned off browser scanning, Receive offered setup again and both previous USDC receipts were still visible in Activity.
- **Home balances in two real Chrome profiles.** With no private scan history, the clean profile showed 0.728669 ETH, 19 USDC and $0.00. An independent read of the same public account returned 0.728668534787093512 ETH and 19 USDC. The profile that had discovered both notices previously displayed only 1 USDC under “Combined Sepolia balances.” After loading the exact candidate extension ZIP, Home showed **20 USDC** (19 public plus 1 held privately), **0.729169 ETH** combined, funded asset rows for ETH and USDC, and **$0.00** in testnet value. This check used the existing discoveries after browser scanning had been turned off.

## Repeating the checks

Use a fresh Chrome profile, a separate test vault, your own Sepolia endpoint and disposable faucet funds. Keep keys, passwords, the encrypted backups and private RPC URLs out of the test record. Compare the full recipient and fee cap in the native review, verify each receipt’s status and compare the token balances before and after withdrawing. A scan can match the announcement once it finalizes. Payment progress can advance at successful inclusion.

These walkthroughs cover an arm64 Mac and Chrome with real receipts. Windows and Linux run the automated suites in CI. A physical second-computer restore, hardware signing devices and a human usability trial with the intended audience require separate sessions.

### Automated check for each proposed release

Run `make extension-ci` from the repository root on macOS or Linux with Go,
Node, pnpm, Python 3, Bash, Make, curl, unzip and shasum. Linux needs the
Playwright Chromium system libraries. The command installs the project’s
Chromium version and downloads the two historical ZIPs from GitHub.
All browser profiles, vaults and credentials are disposable. No live RPC,
real keys or funds are needed.

The [Extension workflow](../.github/workflows/extension.yml) uses the same
checks. To diagnose a failure, rerun the affected step from the root after
its prerequisites have succeeded.

| Command | What it verifies |
| --- | --- |
| `make extension` | Frozen install, lint, types, integration tests and the 0.1.1 setup regression tests |
| `bash .github/release/check-extension.sh package` | Build two ZIPs for the manifest version, check the source commit and compare SHA-256 |
| `node walletchan/apps/extension/scripts/stealthvault-onboarding-smoke.mjs` | Check onboarding, artwork, lock, explorer and Sepolia Send routing in the built wallet |
| `bash .github/release/check-extension.sh pairing` | Build the desktop test host, verify both install orders, check the distinct 0.1.0 origin and upgrade the stable 0.1.1 wallet in place |

During 0.1.1 setup a blocked IndexedDB reset can outlive its error response.
The test waits for the welcome screen and retries only that specific initial
request once, using the same session ID within a shared ten-second deadline.
A second failure or timeout stops the check. Credential setup, account creation,
upgrade and unlock must each succeed on the first attempt. See the
[verification procedure](../AGENTS.md#verify-before-handoff) before reporting
a PR ready.

### December 5 · automatic pairing and in-place upgrades

Using the macOS arm64 candidate, two independent Chrome profiles loaded the normal ZIP from different folders. Both got the same release ID. Installing the desktop first and installing Chrome first both allowed the first account request without entering an ID or restarting the extension. A separate visible run created a fresh account in the desktop app, opened the native sharing review from Chrome, allowed that one account, completed wallet setup and checked the matching Sepolia address on Home. The test profile and vault were isolated from the normal Chrome installation.

The upgrade test first created and locked a password-protected account with the published 0.1.0 Chrome ZIP. It replaced the extension files in place with Legacy-Upgrade and registered the new desktop. The original Chrome ID and single allowed origin survived. Unlocking with the original password showed the existing account. That candidate used a separate Legacy-Upgrade ZIP. The current Extension workflow checks both install orders, verifies the separate origin of the published 0.1.0 wallet and tests an in-place upgrade from the published fixed-ID 0.1.1 wallet. The Vault workflow checks registration with the packaged binary on macOS, Windows and Linux.
