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
| `maxGas` | `100000` | Highest gas limit accepted |
| `maxFeePerGasGwei` | `50` | Highest max fee per gas accepted, in whole gwei |

With the defaults, the most a single transaction can pay in fees is
0.005 ETH.

## Reading the fee lines {#review}

You pay *gas used × (base fee + tip)*, never more than *gas limit × max fee
per gas*. The review shows that worst case as **Max network fee**, and **Max
total cost** adds the amount.

A plain ETH transfer uses 21 000 gas; the extension adds 20%, giving 25 200.
If the extension cannot estimate gas, it falls back to a 200 000 gas limit,
which the default `maxGas` refuses. Retry once the RPC answers, or raise the
limit only if you know why the transaction needs it. The vault cannot see
chain state, so it judges only the numbers in the request.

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
