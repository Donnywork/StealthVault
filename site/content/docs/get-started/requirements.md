---
title: Requirements
description: Operating system, tools and test funds you need before building.
weight: 10
---

| Need | Version or note |
| --- | --- |
| Operating system | macOS or Linux. Windows is planned. |
| Browser | Google Chrome, preferably a separate profile for testing |
| Git | Any recent version |
| Go | 1.27.3 or newer, to build the vault |
| C compiler | Optional on macOS: enables the native clipboard (cgo) |
| Node.js and pnpm | Node 23 (see `walletchan/.nvmrc`) and pnpm 10.34.9 through Corepack, to build the extension |
| Sepolia ETH | A small amount from a Sepolia faucet or another test account |

> [!CAUTION] Test keys only
> StealthVault refuses every chain except Sepolia. Do not import a key that
> has ever held real funds.

Python 3.9+ is needed only to run the vault's terminal test suite
(`make check`), not to use it.
