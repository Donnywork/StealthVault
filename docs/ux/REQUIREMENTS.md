# StealthVault desktop UX: design requirements

Status: **proposal**, not yet scheduled as roadmap tasks. This file is the
source of truth for the GUI design; `desktop-ux.html` in this folder is the
visual reference. Open the HTML in a browser to see it: about a third of the
screens and the working prototype are drawn by its script, so the raw HTML
does not show them. Screen IDs (e.g. **3.6**) match the HTML. The **Theme:
Auto / Light / Dark** switch at the top right of the page shows every screen
in either theme.

The HTML is a design document only. It loads web fonts and is not app code;
the app itself must keep every rule in `AGENTS.md` and `docs/DESIGN.md`
(no network, what is shown is what is signed).

Target user: "grandma" — a non-technical older person who must be able to set
up, receive, approve, refuse a scam, restore and lock **with no instructions**.

## 1. Rules every screen follows

1. **Light and Lock always visible.** Same place on every screen, never in a menu.
2. **Colour plus words.** Every state has its own words; colour is only a second hint.
   No meaning carried by a dot or colour alone.
3. **Lock hides everything, loses nothing.** While locked nothing can be approved.
   Waiting requests stay waiting (up to 5 min); a running countdown is cancelled.
4. **Off means off.** With browser requests switched off the relay answers
   "not accepting requests" at once, and Home says it is off.
5. **Click to send, 15 seconds to cancel.** Send starts a 15 s countdown;
   Cancel is the big, focused button (Enter and Esc cancel). Saying no is one click.
6. **No surprises under the mouse.** New requests arrive as a banner, never a
   screen swap. Buttons ignore clicks for 1 s after any screen appears.
7. **Which window, always.** Chrome says when to look at StealthVault, and
   StealthVault says when to look at Chrome.
8. **Say who said it.** "Checked" only for what StealthVault verified itself.
   Balances, prices, "arrived" and "final" are labelled "your browser wallet says".
9. **Big and labelled.** 16 px text minimum in the real app, 44 px targets,
   every icon has a name (hover/focus tooltip; shown under the icon in the first week).
10. **Test and real never look alike.** Amber "Test money" strip with no dollar
    values; blue "Real money" strip with prices.
11. **Light and dark themes.** Every colour has a light and a dark value; both
    themes meet WCAG AA contrast (4.5:1 text, 3:1 large text and controls) and
    keep the same meaning colours (§2, Theme).
12. **Grandma test.** Three people over 70, no instructions: set up, receive,
    approve a send, refuse the scam, restore on a second computer, lock.

## 2. Window chrome (every screen)

- **Network strip** at the very top:
  - Test: amber, "Test money only · not real", button **⇄ Switch to real**.
  - Real: blue, "Real money · Ethereum", button **⇄ Switch to test**.
  - Switch to real opens a pop-up with the password (**3.18**); switch to test is one click.
  - The button is hidden while locked and while a request is in review or countdown.
- **Bar:** shield + "StealthVault", the connection light, the Lock button
  (closed padlock + "Lock"; "Locked" when locked).
- **Connection light** (clicking it only opens the connection panel **3.10**):

  | State | Words | Meaning |
  | --- | --- | --- |
  | on | Connected | Open, accepting requests, browser wallet checked in |
  | wait | Waiting for Chrome | Accepting, but Chrome/extension not seen |
  | off | Browser requests off | User switched it off; Home shows an amber "Turn on" banner |
  | lock | Locked · requests wait | Nothing can be approved; requests wait on the lock screen |
  | setup | Not set up | Native-messaging manifest not installed |

- **Tabs** at the bottom, icon + word: Home (house), History (clock), Settings (gear).
- **Theme:** follows the computer's light/dark setting unless the user picks
  one in Settings → Appearance (**8.11**): Match this computer (default) /
  Light / Dark. Applied at once, remembered per computer. Rules for both themes:
  - Same meaning colours in both: green = go/connected/on, amber = needs
    attention/test money, red = danger, grey = off/locked, blue = real money.
    Only their shades change (darker on light, lighter on dark).
  - Status buttons, the network strip and alerts keep their words; colour is never
    the only signal.
  - The QR card stays white with dark modules in both themes (phones need it);
    it gets a thin outline so it doesn't merge into a white pop-up.
  - Token and avatar colours are checked against both backgrounds.
  - The webview uses `color-scheme: light dark`, so native controls (inputs,
    scrollbars) match.
  - The design page's palette (CSS variables in `desktop-ux.html`, e.g.
    `--go: light-dark(#157347, #2fa86a)`) is the starting point.
- **Pop-ups** (Receive, network switch) sit over the dimmed screen; Close, Esc,
  or a click outside closes them and returns to the screen unchanged.

## 3. Home and the account card

Home, top to bottom: optional banner (new request / requests off / waiting for
Chrome / payment on its way / arrived) → **Total of all accounts** → one card per
account → "+ Add account" and "Find private payments" → link "What's on a card?".

**Total of all accounts**
- Test network: no dollar values. Shows "1.02 ETH + 135 USDC", a
  "Test coins · no real value" tag, and one row per token with which account holds how much.
- Real network: dollar total, a bar split by token, tiles with value and share per token.
- Footer: "Your browser wallet says, N minutes ago. Private payments last checked …".
- New account with nothing: "Nothing here yet" + how to receive (**3.9**).

**Account card** (all actions on the card, nothing hidden behind "More"):
1. Avatar · **name** with a ✎ Rename button right after it · amounts on the right
   (per token on test; dollar value on real). Under the name: "N private addresses",
   and "X on its way" while a payment is pending.
2. Address in the standard format, with **Copy** and **Receive (QR)** icon buttons
   right beside it.
3. Two **status buttons that say their state in words**:
   - "✓ In browser wallet" (green) / "Not in browser wallet" (amber)
   - "✓ Private: On" (green) / "Private: Off" (grey)
   Clicking one opens a small panel on the card with one clear action
   (Share / Stop sharing; Turn on / Turn off). Rename opens a name field + Save.
4. **More ▾** — a full-width bar that opens only: holdings table
   (Token · Ready to spend · In private addresses · [Value on real]) and the
   list of private addresses the account controls.

Private address rows: name, address, tag (amount / "Needs ETH" / "Spent");
opened: full address, when received, spent or not, how to spend it.
**No Copy button** on one-time private addresses. "Needs ETH" opens **3.15**.

**Receive** (pop-up, **3.5–3.7**)
- If private receiving is on: first "How should people pay you?" — Normal address
  (easiest, works everywhere, publicly visible) or Private address (unlinkable;
  sender's wallet must support it). Otherwise straight to the QR.
- QR card (white, account avatar in the centre) with the address beside it in
  groups of four, first two and last two groups bold; "Check the bold start and
  end match on the sender's screen"; Copy address.
- Receive privately: QR plus the full `st:eth:` address wrapped under it.
- If there is no backup yet, Receive first shows **3.16** "Save a backup before you receive money".
- QR is generated locally in the window, never fetched.

## 4. Screen inventory

### 1. First time
| ID | Screen | Requirements |
| --- | --- | --- |
| 1.1 | Welcome | "Start fresh" and "I've used StealthVault before" (→ 1.7); says the Chrome extension is also needed |
| 1.2 | Password | Rule shown first (≥ 8 characters, four random words suggested), strength meter, typed twice, "Write it down". Both entries must match and meet the minimum |
| 1.3 | First account | Created automatically and named |
| 1.4 | Connect to Chrome | One button writes the native-messaging manifest; light goes green |
| 1.5 | Browser wallet missing | Numbered steps to add StealthVault Wallet in Chrome; Try again; app never opens a web page |
| 1.6 | Backup | Lists cloud-synced folders found on disk (Google Drive, Dropbox, iCloud Drive, OneDrive) or any folder/USB; "Keep this copy up to date" ticked; says the copy is locked with the password |
| 1.7 | Bring back a backup | Finds copies in cloud folders; then password (2.1), Connect (1.4), re-check for private payments since the copy |

### 2. Lock and open
| ID | Screen | Requirements |
| --- | --- | --- |
| 2.1 | Locked | One field, Open; "Forgot your password?" |
| 2.2 | Wrong password | Says what to check (Caps Lock); keeps focus |
| 2.3 | Request waiting while locked | Banner "Your browser wallet is waiting"; requests wait 5 min; Lock never asks and never cancels requests |
| 2.4 | Auto-locked | Says why; time set in 8.2 |
| 2.5 | Forced lock | File changed / save uncertain (`ErrChanged`, `ErrUncertain`); check History before re-approving |
| 2.6 | Already open | Another StealthVault window owns the file |
| 2.7 | Forgot password | Honest: nobody can reset it; where to look; older backups open with the old password |

### 3. Home, receiving and connection
| ID | Screen | Requirements |
| --- | --- | --- |
| 3.1 | Home (test) | As §3 |
| 3.2 | Account opened | Holdings split ready / private |
| 3.3 | Private addresses opened | No Copy on one-time addresses; "Needs ETH" tag |
| 3.4 | Home (real, later) | Dollar values, blue strip |
| 3.5 | Receive: which kind? | Pop-up, Normal vs Private |
| 3.6 | Receive | Pop-up QR, grouped address, Copy |
| 3.7 | Receive privately | Pop-up, meta-address under QR |
| 3.8 | A request arrives | Banner with Review; window raised without taking the keyboard |
| 3.9 | Nothing here yet | First-week icon names |
| 3.10 | Connection panel | The only on/off switch; last check-in; "Can see your accounts · Stop"; Paste instead |
| 3.11 | Requests turned off | Amber Home banner with Turn on; persists across Lock/Open |
| 3.12 | Waiting for Chrome | Instructions + "Set up the connection again" |
| 3.13 | Not set up | Connect to Chrome |
| 3.14 | Paste a request | Warning: only paste a request you just made; review labelled "Pasted request" |
| 3.15 | Needs ETH to move | Ask sender to add ETH (private) or fund from own account (links them → 4.18) |
| 3.16 | Backup before receiving | Save now / receive without (keeps amber reminder) |
| 3.17 | Hover and click | Tooltip on icons; status-button panel |
| 3.18 | Switch to real money | Pop-up with password; Stay on test / Switch to real |

### 4. Requests to approve
| ID | Screen | Requirements |
| --- | --- | --- |
| 4.1 | Send money | Amount, From (with **Change**) and To with name, avatar, address; fee and total at most; "Checked: this is exactly what will be signed"; "1 of N waiting · See all" |
| 4.2 | All details | Who / Money / Technical with plain hints: full addresses, wei, gas × gwei, tip, nonce, chain ID, fee limit, signing hash; Copy technical review |
| 4.3 | From a private address | Names the private address and its controlling account; ownership check in details |
| 4.4 | 15 s countdown | Cancel big and focused; Send now secondary; pauses while the window is in the background; Lock/close/request end cancels |
| 4.5 | Share accounts | Asked once per computer; undo in 3.10 |
| 4.6 | Sign in to a website | Names the site; only for plain messages |
| 4.7 | Risky permission | Unlimited / long-lived / unknown spender; red; "Don't allow" is the main button |
| 4.8 | Swap | Exchange, fee at most, "Price good until" |
| 4.9 | Private payment | 3 steps (ETH for fees, tokens, announcement), each approved separately; what happens if stopped early |
| 4.10 | Never sent here | Amount, From/To, scam warning; "Don't send" main; "I'm sure, review again" |
| 4.11 | Stopped | Fee above limit (in ETH, not gwei), expired price, unsupported, wrong network, ended during countdown; only OK |
| 4.12 | Approved | "Approved. Your browser wallet is sending it now." Signed and saved in History first |
| 4.13 | Refused | One click; "Your browser wallet has been told" |
| 4.14 | Same request twice | Matches an approval in the last 10 min; "Don't send" main |
| 4.15 | Waiting list | Shows queue; Refuse all |
| 4.16 | Permission for a known exchange | Exact amount, short time, allow-listed spender; calm screen; step 1 of the swap |
| 4.17 | Look-alike address | Same start and end as a known address, different middle; differing groups highlighted; red |
| 4.18 | Moving private money home | Privacy warning (amber); "Don't move it" main |
| 4.19 | Old request | Waited > 3 min: "Fees may have changed"; Get a fresh one / Review anyway |
| 4.20 | Pay from another account | Picker from Change; asks the browser wallet to rebuild; picking an unshared account shares it |
| 4.21 | Redoing | First request refused, nothing signed; new one returns marked "Redone from …" |

### 5. In Chrome (extension side)
| ID | Screen | Requirements |
| --- | --- | --- |
| 5.1 | Waiting for you | "Check and approve in StealthVault"; mini picture of the window; Show StealthVault / Cancel request |
| 5.2 | Locked or closed | Payment waits up to 5 min; if the app isn't running, "Open StealthVault…"; relay never starts the app |
| 5.3 | After approval | Approved → Sent → Arriving → Arrived; result reported back to StealthVault |
| 5.4 | Refused or cancelled | "You said no in StealthVault. Nothing was sent." |
| 5.5 | Not sent | "No money left your account"; Try again = new request |
| 5.6 | No answer | Checklist (open? unlocked? light green? set up again) |
| 5.7 | Paying privately | "Add a little ETH so Bob can move it" ticked by default for tokens |
| 5.8 | Versions don't match | Plain update steps |
| 5.9 | Pay from | Picker of shared accounts and their private addresses with spendable amounts; unshared accounts greyed with how to fix |

### 6. After you approve: status and History
| ID | Screen | Requirements |
| --- | --- | --- |
| 6.1 | Home, on its way | Banner + "X on its way" on the card; green "Arrived" banner with OK |
| 6.2 | History list | Bank-statement rows; amount = what actually left (fee only if failed, 0 if not sent); status tag |
| 6.3 | One record | Timeline: Approved → Sent (checked: hash matches) → Arrived → Final (browser wallet says) |
| 6.4 | Stuck | After 5 min; speed up/cancel start in Chrome; "Don't send it again" |
| 6.5 | Speed up | Same-nonce replacement review; not flagged as duplicate |
| 6.6 | Cancel | 0 ETH to self, same nonce; costs nothing if the original already went |
| 6.7 | Failed on the network | Fee paid; never "nothing left" |
| 6.8 | Not sent | Also "Replaced by the faster payment" / "Cancelled" |
| 6.9 | No news | No report for 20 min; Copy reply again; don't re-approve |
| 6.10 | Private payment progress | Per-step status; next step only after previous arrived |

### 7. Account actions
| ID | Screen | Requirements |
| --- | --- | --- |
| 7.1 | Card guide | Explains pencil, status buttons, Copy, Receive |
| 7.2 | Turn on private receiving | Explains publishing once with a small approved fee |
| 7.3 | Add account | Create new (recommended) or import key file |
| 7.4 | Find private payments | Automatic while connected; last checked; Check now; paste fallback |
| 7.5 | Share an account | After Add account; same as the card's status panel |

### 8. Settings
| ID | Screen | Requirements |
| --- | --- | --- |
| 8.1 | Settings | Network, Appearance, Browser connection, Lock itself after, Fee safety limit, Backup, Change password, Advanced; About |
| 8.2 | Auto-lock | 5 / 10 (recommended) / 30 min / 1 h / Never (warning); also locks on sleep unless Never |
| 8.3 | Fee safety limit | Normal / Higher / Custom; never offered from a stopped request |
| 8.4 | Backup | Place, file, last saved, "Update after every change", Back up now, Change place |
| 8.5 | Change password | Updates the auto-backup copy; tells to delete other copies |
| 8.6 | Advanced | File location, Check the file is healthy, Delete old history, Remove from this computer, Show secret key (red) |
| 8.7 | Show secret key | Scam check, 30 s wait, password again |
| 8.8 | Network | Test money / Real money; same switch as the top strip |
| 8.9 | About / updates | Versions; update available as told by the browser wallet; manual install steps |
| 8.10 | Backup conflict | Never overwrite a newer copy; one computer at a time |
| 8.11 | Appearance | Match this computer (default) / Light / Dark; same meaning colours in both; QR stays white |

## 5. Words

| Today | Say instead |
| --- | --- |
| unlock / lock vault | Open / Lock |
| vault, vault file | StealthVault, StealthVault's file |
| WalletChan, extension, wallet | your browser wallet (StealthVault Wallet only when pointing at its icon) |
| listening on / off | Accept requests from my browser wallet |
| sign, approve, type code | Send / Swap / Sign in / Don't send |
| envelope, JSON | a request from your browser wallet |
| nonce, gas, gwei, tip | Fee, at most X ETH (details folded) |
| chain ID 11155111, Sepolia | Test money only · not real |
| stealth address / meta-address / scan | Private address / Receive → Private / Find private payments |
| permit, approve(spender) | Lets a website take your [token] |
| export, verify, history clear | Show secret key / Check the file is healthy / Delete old history |

Accounts use one name everywhere; addresses use one format everywhere
(`0x12a4 E0c9 … e8F2 77e0`: groups of four, first two and last two).

## 6. What the back end and extension would need

Changes to `docs/DESIGN.md` are marked. None of this is implemented.

**Vault (desktop app)**
- `/api/status`: listening on/off, manifest installed, last check-in, lock reason.
- On/off switch endpoint, remembered across Lock and Open.
- **Requests wait while locked** (up to 5 min) and show on the lock screen —
  changes DESIGN §17.2 (today: not accepting while locked).
- **Countdown replaces "Approve enabled after ~1 s"** (§17.2): `POST /api/approve`
  only at 0 or on Send now; pauses in background; Lock/close/request end cancels.
  The 1 s click guard stays for every new screen.
- Raise the window on the user's "Show StealthVault" click.
- Duplicate detection (same to, value, data within 10 min); expose the queue; refuse all.
- Review checks: permit/approval classification (exact + short + known spender
  vs anything else), look-alike recipient, private-to-own-account transfer,
  request age > 3 min, private address with tokens but no ETH.
- Same-nonce replacement recognised as speed-up/cancel, not duplicate.
- Refusal code asking the extension to rebuild from a chosen account (4.20); the vault never edits a request.
- Keep found private addresses (address, ephemeral key, date, amount, spent flag)
  encrypted under their account — changes DESIGN §9 (scan results not saved today).
- Status updates appended to History records; reported tx hash checked against the signed bytes.
- `getAccounts` consent once per computer (today once per session, §17.2);
  track which accounts the extension has confirmed.
- Network setting (Test/Real) per vault, synced to the extension; balances,
  History and prices per network. Real network itself is later work (DESIGN is Sepolia-only).
- Auto-lock including Never and lock on sleep; Remove from this computer;
  secret-key export behind the 8.7 wait.
- Backup to a chosen folder: detect cloud folders by local path only, atomic
  write, optional after every save, save counter (never overwrite a newer copy),
  re-encrypt on password change, restore re-scans announcements. The sync app
  uploads; StealthVault never does.
- QR encoder (vendored in the webview, or a Go library — new dependency, needs approval).
- Version handshake in `ping` (app + protocol versions).
- Appearance setting (auto / light / dark) stored per computer; the GUI listens for
  the OS theme change while on "Match this computer".

**Extension (walletchan, new files + thin hooks)**
- Waiting / locked / no-answer / refused / not-sent screens (5.1–5.6).
- Status reports after broadcast: sent (hash), arrived, final, failed (reverted, fee paid),
  not sent, replaced/cancelled; no report for 20 min → vault shows 6.9.
- Balances per address and (real network only) USD prices, one-way, display-only,
  kept in memory by the vault and cleared on Lock — needs `vault/docs/ENVELOPE.md`.
- Automatic announcement scan while connected (paste stays the fallback).
- "Pay from" picker (5.9); rebuild on the vault's refusal code (4.20/4.21).
- ETH top-up ticked by default for private token payments (5.7); private payment steps only after the previous arrived.
- Report the newest desktop version it knows (5.8, 8.9).

## 7. Open points

- QR codes in the HTML are placeholder patterns, not scannable.
- Edge and Brave: later; native-messaging manifests differ per browser.
- Real network: design only; needs its own task and a DESIGN update.
- Which roadmap tasks own these changes is not decided yet.
