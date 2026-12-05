import { spawnSync } from "node:child_process";
import { copyFile, readFile, writeFile } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const extensionRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const packageJson = JSON.parse(
  await readFile(resolve(extensionRoot, "package.json"), "utf8"),
);
if (packageJson.license !== "GPL-3.0-only") {
  throw new Error("Extension package license must remain GPL-3.0-only");
}

const buildDirectory = resolve(
  extensionRoot,
  process.env.BROWSER === "firefox" ? "build-firefox" : "build",
);
await Promise.all([
  copyFile(resolve(extensionRoot, "../../CHANGES.md"), resolve(buildDirectory, "STEALTHVAULT_CHANGES.md")),
  copyFile(resolve(extensionRoot, "COPYING"), resolve(buildDirectory, "LICENSE.txt")),
  copyFile(
    resolve(extensionRoot, "THIRD_PARTY_NOTICES.md"),
    resolve(buildDirectory, "THIRD_PARTY_NOTICES.txt"),
  ),
]);

const revision = spawnSync("git", ["rev-parse", "HEAD"], {
  cwd: extensionRoot,
  encoding: "utf8",
}).stdout?.trim();
const repoUrl = "https://github.com/Donnywork/StealthVault";
const source = /^[0-9a-f]{40}$/.test(revision ?? "")
  ? `${repoUrl}/tree/${revision}/walletchan`
  : "the source archive used to build this copy";
const sourceNotice = `StealthVault Wallet Chrome/Firefox Extension ${packageJson.version}
Based on WalletChan. Fork modifications are listed in STEALTHVAULT_CHANGES.md.

License: GNU General Public License version 3 only (GPL-3.0-only)

Corresponding source: ${source}
Build instructions: see site/content/docs/get-started/build.md in that checkout.

The exact unmodified snarkjs 0.7.5 source bundled by this extension is at:
https://github.com/iden3/snarkjs/tree/v0.7.5

Exact source locations for its GPL dependencies are listed in
THIRD_PARTY_NOTICES.txt.

If a release tag or source archive is unavailable, do not distribute this
binary. Contact the publisher through:
${repoUrl}
`;
await writeFile(resolve(buildDirectory, "SOURCE_CODE.txt"), sourceNotice);

process.stdout.write(
  `Packaged GPL, third-party, and source notices in ${buildDirectory}.\n`,
);
