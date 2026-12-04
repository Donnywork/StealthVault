---
title: FAQ
description: Short answers to common questions.
weight: 40
---

**Can I use StealthVault on mainnet?**
No. The vault refuses every chain except Sepolia (11155111).

**Does the vault ever go online?**
No. It never opens a network connection, and a test fails the build if the
binary links HTTP, TLS, RPC or peer-to-peer packages. See [Security](/security/#no-internet).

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

**Can I import an existing key?**
Yes, from a Web3 Secret Storage (v3 or v1) key file, such as geth or Foundry
write: `svault import FILE`. A raw private key, as MetaMask exports it, is not
accepted. Only use keys that have never held real funds.

**Why was my request for 248,869 gas refused?**
Check **Settings → Fee safety limits**. New vaults allow 300,000 gas. A vault created with a 100,000 limit retains it after an upgrade. First funding of a new Sepolia address can require more gas. Check the maximum fee shown with the request. [Gas and fee limits](/docs/guides/fee-limits/)

**Where is the desktop app?**
Build and launch the desktop executable, then choose a backup folder in Settings. [Desktop getting started](/docs/get-started/desktop/)
