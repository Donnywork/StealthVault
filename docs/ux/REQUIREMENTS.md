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

1. **Browser wallet button and Lock always visible.** Same place on every screen, never in a menu.
2. **Colour plus words.** Every state has its own words; colour is only a second hint.
   No meaning carried by a dot or colour alone.
3. **Lock hides everything, loses nothing.** While locked nothing can be approved.
   Waiting requests stay waiting (up to 5 min); a running countdown is cancelled.
4. **Off means off.** With the browser wallet switched off the relay answers
   "not accepting requests" at once, the browser wallet says so in plain words
   (5.10), and Home shows one grey line with Turn on. It starts **On** and
   remembers the user's choice.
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
10. **Test and real never look alike.** The amber "Test money" strip identifies Sepolia. Each account displays a fixed "$0.00 · Testnet" under its name. Real networks use the blue strip and wallet-supplied prices.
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
- **Bar:** shield + "StealthVault", the Browser wallet button, the Lock button
  (closed padlock + "Lock"; "Locked" when locked).
- **Browser wallet button.** Says its state once, in words; there is no second
  banner saying the same thing. Clicking it opens the Browser wallet page
  **3.10**, except when locked:

  | State | Words | Colour | Click |
  | --- | --- | --- | --- |
  | on | Browser wallet: On | green | 3.10 |
  | wait | Open Chrome | amber (she has to act) | 3.10 |
  | off | Browser wallet: Off | grey (a choice, not a problem) | 3.10 |
  | lock | Unlock to approve | grey | moves focus to the password box |
  | setup | Set up browser wallet | amber | setup (1.4 / 3.13) |

- **Pages with ‹ Back.** 3.10 is a page, not a pop-up: **‹ Back** at the top
  left (and Esc) returns to the screen it was opened from (Home, History or
  Settings) at the same scroll position, and that tab stays highlighted.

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
- Test network: show total token quantities. Shows "1.02 ETH + 135 USDC", a
  "Test coins · no real value" tag, and one row per token with which account holds how much.
- Real network: dollar total, a bar split by token, tiles with value and share per token.
- Footer: "Your browser wallet says, N minutes ago. Private payments last checked …".
- New account with nothing: "Nothing here yet" + how to receive (**3.9**).

**Account card** (all actions on the card, nothing hidden behind "More"):
1. Avatar · **name** with a ✎ Rename button right after it · amounts on the right
   (per token on test; dollar value on real). On Sepolia, show **$0.00 · Testnet** beneath the name even before balances arrive. Also show "N private addresses",
   and "X on its way" while a payment is pending.
2. Address in the standard format, with **Copy** and **Receive (QR)** icon buttons
   right beside it. The two status buttons follow on the same row when space permits and wrap together on smaller windows.
3. Two **status buttons that say their state in words**:
   - "Browser sharing: On" (green) / "Browser sharing: Off" (grey). This is the saved permission for that account.
   - "✓ Private: On" (green) / "Private: Off" (grey)
   Clicking one opens a small panel on the card with one clear action
   (Share / Stop sharing; Turn on / Turn off). Rename opens a name field + Save.
4. **More ▾** — a full-width bar that opens only: holdings table
   (Token · Ready to spend · In private addresses · [Value on real]) and the
   list of private addresses the account controls. Include only tokens with a positive reported amount in either column. An empty report shows "No positive balances reported." If a shared account has no report, ask the user to open the wallet, to add the account if a fresh wallet account list omits it, or to wait for balances if it is enrolled.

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
- If there is no backup yet, Receive first shows **3.16** “Back up your vault”, with Close at the top right, a one-sentence explanation, and separate **Save backup…** and **Continue without backup** actions.
- QR is generated locally in the window, never fetched.

## 4. Screen inventory

### 1. First time
| ID | Screen | Requirements |
| --- | --- | --- |
| 1.1 | Welcome | "Start fresh" and "I've used StealthVault before" (→ 1.7); says the Chrome extension is also needed |
| 1.2 | Password | Rule shown first (≥ 8 characters, four random words suggested), strength meter, typed twice, "Write it down". Both entries must match and meet the minimum |
| 1.3 | First account | Created automatically and named |
| 1.4 | Connect to Chrome | One button writes the native-messaging manifest; the top button says "Browser wallet: On". The switch starts On and is remembered from then on |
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
| 3.10 | Browser wallet | Page with **‹ Back** (and Esc) to where it was opened from. The only on/off switch, "Browser wallet: On/Off" with one line saying what it means; takes effect at once, no password. "Only Chrome on this computer — never the internet." Last seen. "Accounts it can see" with a tick per account (same setting as each card's "Browser sharing" button). Small links: Set up again, Paste a request instead |
| 3.11 | Browser wallet off | Only when the user turned it off. One grey line on Home: "Your browser wallet can't send payments here." + Turn on (works in place). No amber, no paste line. Persists across Lock/Open |
| 3.12 | Chrome not seen | Top button "Open Chrome"; "Your browser wallet is on. Open Chrome and click the StealthVault Wallet icon." + "Set up again" |
| 3.13 | Not set up | "Browser wallet not set up"; button Set up browser wallet (same as 1.4) |
| 3.14 | Paste a request | Reached only from the small link on 3.10. Warning: only paste a request you just made; review labelled "Pasted request" |
| 3.15 | Needs ETH to move | Ask sender to add ETH (private) or fund from own account (links them → 4.18) |
| 3.16 | Backup before receiving | Save now / receive without (keeps amber reminder) |
| 3.17 | Hover and click | Tooltip on icons; status-button panel |
| 3.18 | Switch to real money | Pop-up with password; Stay on test / Switch to real |

### 4. Requests to approve
| ID | Screen | Requirements |
| --- | --- | --- |
| 4.1 | Send money | Amount, From (with **Change**) and To with name, avatar, address; fee and total at most; "Checked: this is exactly what will be signed"; "1 of N waiting · See all" only when N ≥ 2 (true on every review screen) |
| 4.2 | All details | Who / Money / Technical with plain hints: full addresses, wei, gas × gwei, tip, nonce, chain ID, fee limit, signing hash; Copy technical review |
| 4.3 | From a private address | Names the private address and its controlling account; ownership check in details |
| 4.4 | 15 s countdown | Cancel big and focused; Send now secondary; pauses while the window is in the background; Lock/close/request end cancels |
| 4.5 | Share accounts | "Let your browser wallet see these accounts?" Asked once per computer, never after every lock. One tick per account (name, avatar, short address), all ticked to start. Three plain lines: it can show balances and ask you to approve payments; it can't move money, you approve every payment here; your secret keys never leave this computer. **Not now** / **Allow**. "You can change this any time: click Browser wallet at the top." **Details ›** closed by default, in normal text: request number, "Copy technical review". No code box, no internal names (WalletChan, session, ordinary account), normal heading size. Not now shares nothing; the browser wallet may ask again next time Chrome starts, never twice in one session |
| 4.6 | Sign in to a website | Names the site; only for plain messages |
| 4.7 | Risky permission | Unlimited / long-lived / unknown spender; red; "Don't allow" is the main button |
| 4.8 | Swap | Exchange, fee at most, "Price good until" |
| 4.9 | Private payment | 3 steps (ETH for fees, tokens, announcement), each approved separately; what happens if stopped early |
| 4.10 | Never sent here | Amount, From/To, scam warning; "Don't send" main; "I'm sure, review again" |
| 4.11 | Stopped | Fee above limit (in ETH, not gwei), expired price, unsupported, wrong network, ended during countdown; only OK |
| 4.12 | Approved | "Approved. Your browser wallet is sending it now." Signed and saved in History first |
| 4.13 | Refused | One click; "Your browser wallet has been told" |
| 4.14 | Same request twice | Matches an approval in the last 10 min; "Don't send" main |
| 4.15 | Waiting list | Shows queue; Refuse all. Reached from the waiting count, which only shows with 2 or more requests |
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
| 5.6 | No answer | After 5 min. Checklist (open? unlocked? top says "Browser wallet: On"? Settings → Browser wallet → Set up again) |
| 5.7 | Paying privately | "Add a little ETH so Bob can move it" ticked by default for tokens |
| 5.8 | Versions don't match | Plain update steps |
| 5.9 | Pay from | Picker of shared accounts and their private addresses with spendable amounts; unshared accounts greyed with how to fix |
| 5.10 | Browser wallet off | Relay's "not accepting requests" reply, shown at once as "StealthVault's browser wallet is off. Nothing was sent. Open StealthVault and press Turn on." Cancel / Try again. If the app isn't running, 5.2 instead (relay never starts it) |
| 5.11 | No accounts shared | After Not now on 4.5: "No accounts here yet"; how to share from StealthVault; "Ask StealthVault again" shows 4.5 |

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
| 7.4 | Find private payments | Direct users to the account’s Scan → Check now in the extension. Show the latest reported scan block when available, a setup disclosure, and a secondary Paste a scan request action. |
| 7.5 | Share an account | After Add account; same as the card's status panel |

### 8. Settings
| ID | Screen | Requirements |
| --- | --- | --- |
| 8.1 | Settings | Network, Appearance, Browser wallet (opens 3.10; ‹ Back returns here), Lock itself after, Fee safety limit, Backup, Change password, Advanced; About |
| 8.2 | Auto-lock | 5 / 10 (recommended) / 30 min / 1 h / Never (warning); also locks on sleep unless Never |
| 8.3 | Fee safety limit | Normal / Higher / Custom; never offered from a stopped request |
| 8.4 | Backup (implemented) | The Settings row shows the folder and save day, or an attention state. Open Backup for the last successful save, destination, File details with the selectable full path, Update after every change switch, Change folder, and Back up now. The empty state offers Choose a folder. The Home reminder opens this page directly. |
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
| listening on / off, browser requests, connection | Browser wallet: On / Off |
| getAccounts, share ordinary account addresses for this session | Let your browser wallet see these accounts? |
| request id, technical review | Only inside Details |
| Don't allow (for sharing) | Not now |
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

Changes to `docs/DESIGN.md` are marked. The browser wallet switch, saved per-account grants, last check-in, and extension recovery screens are implemented in P10. Other items below describe the target design.

**Vault (desktop app)**
- `/api/status`: listening on/off, manifest installed, last check-in, lock reason.
- On/off switch endpoint, remembered across Lock and Open. **First-run default: On** —
  approved in DESIGN §17.2.
- "Last seen" time of the browser wallet's last check-in, for 3.10.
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
- `getAccounts` consent once per computer, per account (approved in DESIGN §17.2):
  remember the ticked accounts; `getAccounts` answers with only those; the ticks on
  3.10, 4.5 and the cards are one setting. Track which accounts the extension has confirmed.
- Network setting (Test/Real) per vault, synced to the extension; balances,
  History and prices per network. Real network itself is later work (DESIGN is Sepolia-only).
- Auto-lock including Never and lock on sleep; Remove from this computer;
  secret-key export behind the 8.7 wait.
- Implemented for 8.4: native folder chooser, immediate encrypted copy, Back up now, optional automatic updates, full path and last successful save. Home flags a missing or stale copy. Receive offers a backup or an explicit choice to continue. The desktop checks snapshot digests before replacing a backup and preserves the old copy after an external source change. Local sync software handles uploads. Cloud-folder discovery and the guided restore/re-scan flow are later work.
- QR encoder (vendored in the webview, or a Go library — new dependency, needs approval).
- Version handshake in `ping` (app + protocol versions).
- Appearance setting (auto / light / dark) stored per computer; the GUI listens for
  the OS theme change while on "Match this computer".

Transaction review shows the complete, grouped sender and recipient or contract addresses beside any known account names on its first screen. Long addresses wrap. Transaction review uses decoded operation fields with Who, Money and Technical details. In extension Settings → Security, the StealthVault terminal mode row shows its On/Off state. Opening the row or its Settings search result opens a dedicated page with the Show terminal controls switch. Back returns to Security. The extension displays its terminal handoff when this switch is on. Raw request and response fields stay collapsed until opened. A successful browser signing shows a receipt with the next step and keeps the signed bytes available for History recovery. New vaults default to 300,000 gas and 50 gwei. Existing vault limits persist.

**Extension (walletchan, new files + thin hooks)**
- Waiting / locked / no-answer / refused / not-sent screens (5.1–5.6), "browser wallet off"
  (5.10) from the relay's not-accepting reply, "no accounts shared" (5.11) with Ask again.
- After Not now, ask for accounts again only on the next Chrome start or when the user asks.
- Status reports after broadcast: sent (hash), arrived, final, failed (reverted, fee paid),
  not sent, replaced/cancelled; no report for 20 min → vault shows 6.9.
- Implemented on Sepolia: shared, enrolled accounts show reported asset amounts and a nonzero asset count. More lists funded tokens split by main and private addresses and expandable scan results. ETH and pinned USDC use the latest RPC report. Additional tracked Sepolia tokens use the dated wallet portfolio. Private holdings come from saved scan matches. Show their last successful balance read separately from the wallet report and scan checkpoint. Missing reports and partial reports are labelled. The total identifies coverage. Missing reports show unavailable. Lock and Off clear amounts. Private receiving profiles reach the extension’s Receive screen on the next successful check-in. Registration still requires a separate approval. Future network and asset support can extend these display-only reports.
- Registration and sending a private payment complete after one canonical Sepolia block. Receive shows Registered after the current registry confirms the address. A transaction with a missing or orphaned receipt stays pending. A canonical revert shows a failure. Pending registration leaves Send and Swap available for a funded one-time address. Activity links each pending request to its source. Receive retains registration recovery, and a private address retains its own receipt and retry action. Viewing-key setup and incoming-payment discovery use finalized chain data.
- **Scan now** reads the live Sepolia head and searches backwards through up to 7 days by chain timestamp. Show the next block and lower bound during a recent scan. Only finalized payments are eligible. Pause and resume keep the same range. Full history and specific-block searches live under **Search older payments**. After registration, offer **Let this wallet scan for private payments** per account, off by default. Enabling shows a code to match once in StealthVault. Show the last check and **Check now** in the extension. Background checks use the saved viewing key while the browser wallet is unlocked. Pause stops foreground and background checks and preserves the cursor. Turn off removes that key even when Sepolia is disabled. Restore a pending pairing code on reopening Receive or Scan, show its expiry and allow cancellation. Distinguish a first check, a partial check, a successful check, and a failure. Registration changes require pairing again. Show terminal request and response controls only when **Settings → Security → StealthVault terminal mode** is enabled in the extension. It defaults to off.
- "Pay from" picker (5.9); rebuild on the vault's refusal code (4.20/4.21).
- ETH top-up ticked by default for private token payments (5.7); private payment steps only after the previous arrived.
- Report the newest desktop version it knows (5.8, 8.9).

## 7. Open points

- QR codes in the HTML are placeholder patterns, not scannable.
- Edge and Brave: later; native-messaging manifests differ per browser.
- Real network: design only; needs its own task and a DESIGN update.
- Which roadmap tasks own these changes is not decided yet.

### Approved for P10

- The desktop browser wallet starts On for a new vault and remembers Off across lock and restart. Same-user programs can submit requests while unlocked and On. Every payment still needs local approval.
- Account sharing is approved once on this computer, account by account. The consent screen, account cards and Browser wallet page control the same selection. New accounts require an explicit grant. See DESIGN §17.2.


### First-run acceptance in Chrome

On an empty Chrome profile, **Connect StealthVault desktop** must be reachable from the welcome screen. Enrolling one public address must open the wallet on Ethereum Sepolia. If Chrome needs to restart the extension after granting permission, show **Restart wallet**, return to setup, and let the user request the address again. With the normal release ZIP, the desktop registers its one permitted origin on unlock. First use opens the sharing review without a copied ID, extra permission prompt or extension restart. If another wallet was previously paired, **Set up again → Connect release wallet** switches origins and asks for fresh account consent. Source and folder-ID builds can show the ID for advanced troubleshooting. Opening Network settings masks saved RPC credentials. The desktop puts the custom ID field under **Other wallet or development build**.

### Private payment approval

The sender reviews one payment in Chrome and chooses **Review payment in StealthVault**. The wallet then asks the sender to open the desktop app, review the amount, recipient and maximum fee, and return to follow the payment. In a narrow side panel or a wallet tab, that instruction spans the footer above **Cancel desktop request** and the draft editing action. The desktop shows the amount, full sender and one-time recipient, ETH included for a token recipient, and the combined maximum fee. **Don’t send** rejects the entire payment. **Approve payment** covers only the displayed bytes. The browser submits each step and checks its receipt automatically while the wallet page stays open. Technical drawers can show the individual transactions. A partial payment identifies the completed steps and the remaining action.

On a provider rate limit, Scan shows that progress is saved and when the next check can run. It keeps Pause and Turn off available. Completed coverage shows the last checked block.
