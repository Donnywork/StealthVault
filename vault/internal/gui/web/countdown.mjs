// Count only time between consecutive foreground paints. A long frame gap
// can mean that the computer slept without delivering a window blur event.
export class ForegroundCountdown {
  remaining = 15000
  /** @type {number | undefined} */
  previous

  pause() { this.previous = undefined }

  /** @param {number} now @param {boolean} foreground */
  tick(now, foreground) {
    if (!foreground) {
      this.pause()
      return this.remaining
    }
    if (this.previous !== undefined) {
      const elapsed = now - this.previous
      if (elapsed > 0 && elapsed < 1000) this.remaining = Math.max(0, this.remaining - elapsed)
    }
    this.previous = now
    return this.remaining
  }
}
