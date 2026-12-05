---
title: Gas and fee limits
description: How the vault caps what a transaction can cost, and how to change the caps.
weight: 50
---

The extension chooses the gas limit and fees (Slow, Normal, Fast or Custom).
The vault shows the resulting values and refuses anything above your limits,
as a backstop for the moment a review is not read carefully.

| Setting | Default | Meaning |
| --- | --- | --- |
| `maxGas` | `300000` | Highest gas limit accepted |
| `maxFeePerGasGwei` | `50` | Highest max fee per gas accepted, in whole gwei |

With the defaults, the most a single transaction can pay in fees is
0.015 ETH. Existing vaults keep their saved limit, including 100,000 gas on older vaults.

## Reading the fee lines {#review}

You pay *gas used × (base fee + tip)*, never more than *gas limit × max fee
per gas*. The review shows that worst case as **Max network fee**, and **Max
total cost** adds the amount.

A transfer to an already funded address without code typically estimates at 21,000 gas. The wallet’s 20% margin gives 25,200. Funding a new Sepolia address can require more. For example, a request for 248,869 gas fits the new default and exceeds an older 100,000 limit. A missing estimate may produce a 200,000 fallback. Check the recipient, gas estimate and maximum fee before approving. The desktop shows the requested and permitted gas when it refuses a request.

In the desktop app, open **Settings → Fee safety limits** to inspect or change the limits you chose. Prepare a fresh request after a change.

Registering private payments writes the account’s public profile to the Sepolia registry. In the December release test, the wallet estimated 465,905 gas and the transaction used 461,078. That estimate exceeds the 300,000 default. If your vault declines registration, compare the estimate, registry address and maximum network fee. If you choose a higher limit for registration, you can restore your usual limit after inclusion. Estimates vary. [Test registration receipt](https://sepolia.etherscan.io/tx/0x991465d27e2ea263f5fdd5c961ca3cd1a13bfe8df246a14bae9edbb0cb4da1a4)

## Changing a limit {#change}

```bash
svault config -vault personal.lvault                    # show and explain
svault config -vault personal.lvault set maxGas 150000  # change one
```

Or choose `config` in the unlocked session. The vault shows the old and new
worst-case fee and asks for a confirmation code. Lower a raised limit again
when you no longer need it.

Some operations have their own fixed gas ceilings on top of your limit, for
example 553 308 for a registration and 245 520 for a stealth-address spend.
