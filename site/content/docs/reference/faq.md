---
title: FAQ
description: Short answers to common questions.
weight: 40
---

**Can I use StealthVault on mainnet?**
No. The vault refuses every chain except Sepolia (11155111).

**Does the vault ever go online?**
The vault stays offline. It uses a local socket to receive browser requests. The extension contacts the Sepolia RPC. [Offline checks](/security/#no-internet)

**Why do I have to type a code instead of pressing Enter?**
In the terminal, a code you must read from the screen makes approval a deliberate act: a
stray Enter, or text queued in the clipboard, cannot approve. The code is
random and new for every request.

**The extension can see my addresses. Isn't that a leak?**
You choose which public accounts to share. Separately, you can grant Chrome an account’s private viewing key to recognize incoming private payments in the background. Its spending key stays in the vault. [Scanning options](/docs/guides/stealth-payments/#scan)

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
Get the test package for your computer or build the app from source. On macOS, extract the ZIP, move **StealthVault.app** to **Applications**, then open it. [Downloads](/download/)
