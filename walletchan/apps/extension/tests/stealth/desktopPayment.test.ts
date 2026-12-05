import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import { keccak256, parseTransaction, type Hex } from "viem";
import { privateKeyToAccount } from "viem/accounts";
import { publishDesktopPayment, reviewDesktopPayment } from "../../src/chrome/stealth/desktopPayment";
import type { NativeVaultClient } from "../../src/chrome/localVault/nativeClient";

const vectors = JSON.parse(readFileSync(new URL("../../../../../vault/internal/signer/testdata/walletchan_payments.json", import.meta.url),"utf8"));
const signer = privateKeyToAccount(("0x" + "01".padStart(64, "0")) as Hex);

async function fixture(asset = "USDC", corrupt = false) {
  const sample = vectors[asset];
  const plan: Hex[] = sample.params.payment;
  const steps = plan.map(() => ({ status: "ready" }));
  const envelope = (i: number) => JSON.stringify({ ...sample, id: "step" + i, params: { ...sample.params, tx: plan[i] } });
  const at = (i: number) => ({ id:"draft", status:i === 0 ? "review" : "pending", steps, offlineRequest:{ index:i, envelope:envelope(i) } });
  let approvals = 0;
  const client = { exchange: async (text: string) => {
    approvals++;
    const request = JSON.parse(text);
    assert.equal(request.method, "signPrivatePayment");
    const transactions = await Promise.all(plan.map(async raw => {
      const tx = parseTransaction(raw);
      assert.equal(tx.type,"eip1559");
      const signedTx = await signer.signTransaction(tx);
      return { signedTx, hash:keccak256(signedTx) };
    }));
    if (corrupt) transactions.reverse();
    return JSON.stringify({v:1,id:request.id,result:{transactions}});
  } } as NativeVaultClient;
  return { at, steps, plan, approvals:()=>approvals, approve:()=>reviewDesktopPayment("draft",async()=>at(0),client) };
}

for (const asset of ["ETH","USDC"]) test(asset + " uses one review for the exact bytes across inclusion waits", async () => {
  const f=await fixture(asset), signed=await f.approve();
  let submitted=0, polls=0;
  await publishDesktopPayment(signed,async(action,fields)=>{
    if(action==="pollSend") {
      polls++;
      return submitted===f.steps.length ? {id:"draft",status:"confirmed",steps:f.steps} : f.at(submitted);
    }
    const response=JSON.parse(String(fields.response));
    assert.equal(response.id,"step"+submitted);
    assert.equal(response.result.hash,keccak256(response.result.signedTx));
    submitted++;
    return {id:"draft",status:"pending",steps:[{status:"pending"}]};
  },new AbortController().signal,async()=>{});
  assert.equal(f.approvals(),1);
  assert.equal(submitted,f.plan.length);
  assert.equal(polls,f.plan.length);
});

test("substituted signatures are refused before any broadcast",async()=>{
  const f=await fixture("USDC",true);
  await assert.rejects(f.approve(),/differ|match/i);
});
test("a changed second transaction, a repeat or a revert stops the approved plan",async()=>{
  const f=await fixture(), signed=await f.approve();
  const changed=f.at(1);
  const req=JSON.parse(changed.offlineRequest.envelope);
  req.params.tx=f.plan[0]; changed.offlineRequest.envelope=JSON.stringify(req);
  for (const next of [changed,f.at(0),{ id:"draft",status:"pending",steps:[{status:"reverted"}] }]) {
    let sent=0;
    await assert.rejects(publishDesktopPayment(signed,async()=>{sent++;return next},new AbortController().signal),/changed|failed/i);
    assert.equal(sent,1);
  }
});
