import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { WALLET_ICON } from "../../src/chrome/walletIcon";

const root = new URL("../../", import.meta.url);

test("both browser manifests and dapp discovery use the wallet's packaged icons", async () => {
  for (const file of ["public/manifest.json", "manifest.firefox.json"]) {
    const manifest = JSON.parse(await readFile(new URL(file, root), "utf8"));
    assert.equal(manifest.name, "StealthVault Wallet");
    assert.equal(manifest.action.default_title, manifest.name);
    assert.deepEqual(manifest.icons, manifest.action.default_icon);
    for (const size of [16, 32, 48, 128]) {
      const png = await readFile(new URL("public/" + manifest.icons[size], root));
      assert.equal(png.readUInt32BE(16), size);
      assert.equal(png.readUInt32BE(20), size);
      if (size === 128) assert.equal(WALLET_ICON, "data:image/png;base64," + png.toString("base64"));
    }
  }
});
