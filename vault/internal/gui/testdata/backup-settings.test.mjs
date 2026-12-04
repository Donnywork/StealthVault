import assert from "node:assert/strict"
import test from "node:test"
import { backupInfo } from "../web/backup-info.mjs"

const now = new Date(2026, 11, 4, 15, 52)
const current = {
  folder: "/Users/example/Downloads", file: "/Users/example/Downloads/test.lvault",
  saved: now.toISOString(), automatic: true, outdated: false,
}

test("Settings summarizes the destination and day without exposing the file path", () => {
  for (const [folder, place] of [
    [current.folder, "Downloads"], ["/", "/"], ["C:\\", "C:\\"],
    ["F:\\Backups\\Vault", "Vault"], ["\\\\server\\share", "share"], ["/Volumes/A\\B", "A\\B"],
  ]) {
    const info = backupInfo({ ...current, folder }, now)
    assert.equal(info.summary, place + " · Today")
    assert.equal(info.tone, "good")
    assert.match(info.description, /Last saved today at /)
  }
  const older = backupInfo(current, new Date(2026, 11, 5))
  assert.doesNotMatch(older.summary, /Today/)
})

test("a missing or stale backup takes precedence over its last successful save", () => {
  assert.equal(backupInfo(undefined).summary, "Not set up")
  assert.equal(backupInfo({ ...current, saved: "" }).summary, "Not saved yet")
  const outdated = backupInfo({ ...current, outdated: true }, now)
  assert.equal(outdated.summary, "Changes to save")
  assert.equal(outdated.tone, "warn")
  const unavailable = backupInfo({ ...current, outdated: true, error: "Reconnect the drive." }, now)
  assert.equal(unavailable.summary, "Needs attention")
  assert.match(unavailable.description, /Reconnect the drive\. Last saved today/)
})
