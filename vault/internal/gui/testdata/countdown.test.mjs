import assert from "node:assert/strict"
import test from "node:test"
import { ForegroundCountdown } from "../web/countdown.mjs"

test("a send needs fifteen seconds of foreground time", () => {
  const clock = new ForegroundCountdown()
  for (let ms = 0; ms < 15000; ms += 100) {
    assert.equal(clock.tick(ms, true), 15000 - ms)
  }
  assert.equal(clock.tick(15000, true), 0)
  assert.equal(clock.tick(15100, true), 0)
})

test("background time, a blur between paints, and sleep do not count", () => {
  const clock = new ForegroundCountdown()
  clock.tick(0, true)
  assert.equal(clock.tick(500, true), 14500)
  assert.equal(clock.tick(600, false), 14500)
  assert.equal(clock.tick(20000, true), 14500)
  clock.pause()
  assert.equal(clock.tick(20100, true), 14500)
  assert.equal(clock.tick(80000, true), 14500)
  assert.equal(clock.tick(80400, true), 14100)
})
