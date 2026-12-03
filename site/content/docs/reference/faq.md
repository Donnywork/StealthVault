---
title: FAQ
description: Short answers to common questions.
weight: 40
---

**Can I use StealthVault on mainnet?**
No. The vault refuses every chain except Sepolia (11155111).

**Does the vault ever go online?**
No. It contains no network code, and a test fails the build if the binary
links HTTP, TLS, RPC or peer-to-peer packages. See [Security](/security/#no-internet).

**Why do I have to type a code instead of pressing Enter?**
A code you must read from the screen makes approval a deliberate act: a
stray Enter, or text queued in the clipboard, cannot approve. The code is
random and new for every request.

**The extension can see my addresses. Isn't that a leak?**
The extension needs your public addresses to build transactions and show
balances. It never sees private keys, viewing keys or spending keys.

**What if I lose the vault file or its password?**
The keys are gone. There is no seed phrase and no recovery service. Keep
copies of the file and remember the password.

**Can I import a key from MetaMask or geth?**
Yes, from a Web3 v3 (or v1) key file: `localvault import FILE`. Only use keys
that have never held real funds.

**Why does the vault refuse my first transfer to a new address?**
Creating an account on Sepolia can need more gas than the default `maxGas`.
See [Gas and fee limits](/docs/guides/fee-limits/).

**Where is the desktop app?**
It is the next milestone; see [Project status](/docs/overview/status/).
