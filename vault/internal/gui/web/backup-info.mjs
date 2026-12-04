// Keep the full path for File details. A volume root is already its own display name.
/** @param {string} path */
function folderName(path) {
  if (/^[A-Za-z]:[\\/]$/.test(path)) return path
  const segments = path.startsWith("/") ? path.split("/") : path.split(/[\\/]/)
  return segments.filter(Boolean).at(-1) || path
}

/** @param {import("./api").BackupStatus | undefined} backup @param {Date} [now] */
export function backupInfo(backup, now = new Date()) {
  const place = folderName(backup?.folder || "")
  const date = backup?.saved ? new Date(backup.saved) : undefined
  const day = date && (date.toDateString() === now.toDateString() ? "Today" : date.toLocaleDateString(undefined, { dateStyle: "medium" }))
  const time = date?.toLocaleTimeString(undefined, { timeStyle: "short" })
  const saved = day ? "Last saved " + (day === "Today" ? "today" : day) + " at " + time + "." : ""
  if (backup?.error || backup?.outdated) {
    const title = backup.error ? "Backup needs attention" : "Changes need a backup"
    const help = backup.error || "Back up now to save your latest changes."
    return { place, summary: backup.error ? "Needs attention" : "Changes to save", title, description: [help, saved].filter(Boolean).join(" "), tone: "warn", glyph: "warn" }
  }
  if (date) return { place, summary: place + " · " + day, title: "Backup is up to date", description: saved, tone: "good", glyph: "ck" }
  return { place, summary: place ? "Not saved yet" : "Not set up", title: "Save an encrypted copy",
    description: place ? "Back up now to save a copy in your chosen folder." : "Choose a USB drive, a synced folder, or another folder. You’ll need your vault password to open the copy.",
    tone: "neutral", glyph: "folder" }
}
