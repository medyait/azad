# Changelog

All notable AZAD changes are documented here. This project follows Semantic Versioning (`MAJOR.MINOR.PATCH`).

## [Unreleased]

## [2.19.0] - 2026-12-26

### Security: customers' identity
- **The system journal named customers.** The device-limit line held an account name with its address, some errors held a name or a Telegram number, and failed TLS connections held the customer's address. Names are gone from log lines and every public address is written as `[ip]`, on the panel and on nodes. The panel's secret path is no longer logged either.
- **Config names held the buyer's Telegram number** (`main-tg123456789-ab3cd`), so any screenshot led to their profile. Configs of bot buyers now show the server's name only, unless you switch the account name on.
- **The public subscription page** showed the account's note, which for a buyer is their Telegram username. It now shows the service name you set.
- **Nodes no longer get account names**, only a number per account. Names from older versions are also removed from the node's database file. Update the nodes.
- `azad doctor` and `azad logs` leave out addresses, the panel's secret path and the panel's username.

### Added
- **Accounts of bot buyers are named after their Telegram username and the shop**, for example `reza+ZagrosNet_bot`. The text after `+` can be changed. A second purchase gets a number, somebody without a username gets a random name. Existing accounts keep their names.
- **Reports and alerts to the managers**, each with its own switch: a periodic report (hourly, 12-hourly, daily, weekly), Xray stopped, node down (after a number of minutes) and up again, WARP not answering and answering again, high CPU, high memory, heavy use by one customer in a day, and panel logins. A correct password with a wrong two-factor code is reported at once.
- **A Subscription tab in Settings:** a template for config names, a status line with what is left, a message for services that have ended, update interval, Base64 on or off, a download limit per address, and a title, support link, web page and message for apps that show them. The message is also on the subscription page and in the bot's service card.
- Happ: provider ID, hide server settings, No-Limit mode. Happ accepts these only with a provider ID.

### Changed
- "Routing in the subscription" moved to the new tab.
- A manager who had switched "admin alerts" off gets none of the new ones until one is switched on. Otherwise the daily report, high CPU and login alerts are on.

## [2.18.0] - 2026-12-26

### Added
- **New UUID** for a user (user details window, also for team members with the users right). Every location gets a new id, the old config stops at once, the subscription link stays, and a Telegram customer is told to refresh.
- **New Reality keys** for an inbound (edit form, owner only, asks for the password). New key pair and short id; everyone on the inbound has to refresh; bot customers are told.
- The settings page says when there are unsaved changes and keeps Save in view.

### Fixed
- **The ad blocker did not reach nodes**: a customer on a node saw every ad. The switch and your own list now go to the nodes. Nodes need the new agent version.
- "Refuse Iran on the server" let well-known Iranian sites outside `.ir` through (digikala.com, aparat.com, ...). They are now blocked too, from the `category-ir` list in Xray's geo file. The list is not complete.
- Saving an inbound no longer accepts other Reality keys, so a form left open cannot bring a replaced key back.

## [2.17.1] - 2026-12-25

### Fixed
- **"Free port" moved a working inbound.** While editing an inbound on 443 the button offered 8443, because the inbound's own port counted as taken; saving it cut off every user on that port. The number in the box is now kept when the inbound can use it, and when it cannot, a message says which inbound holds it.

### Added
- The edit form warns, before saving, that a port change stops users until their app updates the subscription.

## [2.17.0] - 2026-12-25

### Fixed
- **The panel froze on the SNI test page** and stayed frozen after logging in again, when any saved test had no network name. The server sent `null` where the page expected a list. The lists are now always lists.
- An error on one page no longer stops the rest of the panel: the page says it failed and the menu keeps working.
- The on/off switch sent the whole user back, as the list had last read it. On a list that was open for a while this could undo a renewal or a new traffic limit. The switch now sends on/off only.
- Saving a user no longer accepts a subscription id, so an old form cannot bring back a link that was replaced.
- The edit form reads the user again when it opens.

### Added
- The "Online" page is now **Users**, with two tabs: who is online, and every user, with filters by server, inbound and state, sorting, and pages of 50.
- The same buttons for a user everywhere: QR, details, copy subscription link, reset usage, edit, delete and on/off.
- On a phone each user is a card.

### Changed
- Speed is shown with upload on top and download below.
- The QR window shows the subscription link only; config links are folded away in "details".

## [2.16.0] - 2026-12-25

### Added
- **A second subscription port** (Settings → Subscription, or `azad setting -sub-port-also`). Move subscriptions to another number and keep the old one here: links customers already have keep working. If this port cannot be opened, the panel and the main port keep running.
- A warning when a Reality target is a name Xray itself advises against (`.ir`, `.ru`, `.cn`, apple, icloud, microsoft).

### Changed
- **The installer downloads Xray v26.12.22**, the release this version was tested with, and no longer "latest". `--xray-version` still picks another. `azad update` does not touch Xray.
- On Xray 26.12.22 and later, blocked traffic is refused by a `freedom` outbound with a firewall rule instead of the deprecated `blackhole`. Older cores keep `blackhole`, because they would ignore the rule and let the traffic through.
- A new Reality inbound starts with `www.nvidia.com`; `www.microsoft.com` and `www.apple.com` are no longer suggested. Existing inbounds are not changed.

### Fixed
- Giving the subscriptions a port that an inbound or another program already used was accepted, and the panel then could not start at all. Such a port is now refused, in the panel and in the CLI.

## [2.15.0] - 2026-12-25

### Added
- More Google names in the suggested SNI list: `dl.google.com`, `drive.google.com`, `www.gstatic.com`, `fonts.gstatic.com`, `fonts.googleapis.com` and `www.googletagmanager.com`, next to `www.google.com` and `apps.google.com`.

### Changed
- "Find a good target" lists every site that works, fastest first, in a box that scrolls. It showed the eight fastest only, so a slower site such as Google was never offered.

### Removed
- Iranian sites are no longer offered anywhere: the "Add Iranian sites" buttons of the SNI test and of test links are gone. One typed by hand is still tagged, warned about and never contacted by the server in a team test.

## [2.14.0] - 2026-12-25

### Added
- **Hiddify guides** for Android, iPhone and Windows in the bot, editable in the panel like the other guides.
- **Eight colour themes:** dark, black, navy, forest, plum, dim, light and sepia.

### Changed
- "Default sales inbound" is picked by name from a list instead of typed as a number.
- One customer with several locations on the same server is counted together by the device limit.

### Fixed
- **The device limit did nothing on an inbound routed through WARP**, because the WARP rule was read before the block rule.
- **A blocked device kept its open connections**, so the limit seemed to work only after restarting Xray by hand. The same was true of users who were disabled, expired, out of traffic or deleted: their open connections are now closed.
- An IPv6 client address could not be blocked.
- The Online page now says so when the limit cannot be enforced, instead of failing silently.

## [2.13.0] - 2026-12-25

### Added
- **Country flag per inbound**, picked from a list; it opens the server name in the customer's app. An inbound on a node takes the node's flag when it has none. The node form uses the same list.
- `www.google.com` and `apps.google.com` in the suggested SNI list.
- **Iranian sites** as a separate list for the SNI test and test links, tagged in the results, ranked last in the report and never contacted by the server during a team test.
- The Reality scan warns when the site or its address is in Iran.

## [2.12.0] - 2026-12-25

### Added
- **The owner chooses each user's locations:** one user on several inbounds (this server and nodes) with one link, quota and expiry. A "Users" button on each inbound adds or removes many at once.
- **WARP on nodes:** a separate account per node; the node tests the tunnel before routing anything through it and reports why it failed.
- **WARP ports:** when UDP 2408 gives no answer, 500, 1701 and 4500 are tried and the working one is kept.
- `install.sh --remove-node` removes the agent from a node server.

### Changed
- Deleting an inbound or a node no longer needs the users deleted first: keep them without that location, or move them.
- Deleting a user on several locations asks whether to remove this location or the whole user.
- The database no longer deletes users together with an inbound.

### Fixed
- The number of a deleted inbound stayed in the WARP selection, so saving failed with "inbound N is missing or disabled" and WARP could not be turned on.

## [2.11.0] - 2026-12-24

### Added
- **New bot menu:** buy (green button), my services, renew, prices, installation guides, support.
- **Service card** with time left, traffic left and state, the QR, the single configs and a link to the guides.
- **Installation guides** for Android, iOS, Windows and other devices, editable in the panel.
- **Free test account** (off by default): 500 MB and 24 hours, once per Telegram account, at most 10 a day; all three limits can be changed. It cannot be renewed, sends no reminders, does not make the person a customer and is deleted three days after it ends.

### Fixed
- `azad ssl` failed on a new certificate: current `acme.sh` no longer issues `ec-256` keys without `--force`. It now asks for `ec-384`.
- `azad ssl` installs nothing when issuing fails, so a failed renewal cannot put a new key beside an old certificate.
- Saving the edit form of a user moved its expiry to the end of that day and rounded its traffic limit, even when neither field was touched.

## [2.10.0] - 2026-12-23

### Added
- **Sellers** (new page in the panel, owner only). Each has a customer link `t.me/<bot>?start=s_<code>`; the seller's name is on the receipt. A link binds only someone with no earlier service or order, and the first link stays.
- **Traffic wallet.** After the owner approves the money, a fixed share (set per seller) of the sold volume goes to the seller's wallet. In the bot the seller sees only their own customers, can make a 30-day account from the wallet, or add wallet traffic to one of their services. A running service keeps its end date. The owner is told on every use.
- **Gifts and reports:** the owner adds or removes wallet traffic, sees sales (count, GB, toman; this month and total) and the ledger, and can set a monthly volume above which a Telegram alert is sent.
- **Private receipts channel.** Forward a channel post to the bot to choose it. Only private channels, checked again before each receipt; only the owner's taps approve or reject; if the channel fails, receipts come to the owner's chat as before.

### Fixed
- The job that switches off finished services could write back an old copy of a service that had just been renewed, undoing a paid renewal. It now re-reads the row and writes only the on/off switch.

## [2.9.0] - 2026-12-23

### Added
- **Signed releases.** A key that stays on the owner's computer signs each release (`scripts/sign-release.sh`). Once a key is in the project, `azad update`, the installer and the node's own update refuse anything not signed with it, including an old signed release put up under a newer number. Until the owner runs `keygen`, nothing changes.
- **Take a node out of sales** ("Stop selling" on the Nodes page): its customers stay connected and can renew; new purchases do not go to it. The row shows how many active users are left and when the last one ends.
- **Update Xray on a node** from the panel, to the version this server runs. The download is checked against its digest and must report that version; if the new core does not start, the old one is put back.
- **Telegram alert** to the admins when a node is unreachable or its core is down for 3 minutes, and again when it is back. One message per outage.

### Changed
- `azad update` runs the installer that is inside the downloaded release instead of the one on the repository's branch. It refuses a "latest" that is older than the installed version; `--version vX.Y.Z` goes back on purpose.

### Fixed
- A plan whose location was switched off could still be ordered and paid for, and the order then failed at approval. It is no longer offered.

## [2.8.0] - 2026-12-23

Security release, after a full review of the code. Everyone has to sign in again once after the update.

### Security
- **Backups no longer carry a way in.** Sessions, the old signing secret and the backup password are removed from every backup, and from older backups when they are restored. A backup that leaves the server (download, Telegram) is always locked with a password (AES-256-GCM, `.azb`). Nothing goes to Telegram until a backup password is set.
- **Server-side sessions.** Signing out, a new password or username, and switching two-factor login on end sessions at once. New: "Sign out other devices".
- **Password asked again for sensitive changes** (login, bot token, Telegram admins, card details, backups, team accounts, node tokens, allowlist).
- **Mini app admin** needs Telegram's own signature, not only one made with the bot token. The Reality private key is no longer sent to it. New switch to turn its admin section off.
- **No access log.** The core wrote every customer's address and every site they opened to `xray.log`, without a size limit. It no longer does; an old log with such lines is emptied at the first start, and the file is capped at 10 MB. This applies to nodes too.
- **Traffic numbers from a node have a ceiling.** Extreme values could make the client table unreadable and stop the panel's own core. A database that already has such a row is repaired at start.
- **Client address behind a proxy:** `CF-Connecting-IP` is believed only from Cloudflare's own addresses, and a header can never claim to be the machine itself. A node's address opens only the agents' API, not the panel.
- **Login limit counts attempts before checking them,** so parallel requests cannot get past it. IPv6 is counted per /64.
- **Client names and ids are checked** (staff could create one that kept the core from starting, or whose traffic was not counted). One bad row in the database no longer stops the core: that client is left out and logged.
- **The public port answers every unknown address with the same 404.** The SNI test page and its files are served only under a real link.
- Passwords are hashed with 600,000 PBKDF2 rounds (was 120,000); existing ones are upgraded at the next login. The bot token is no longer sent back to the settings page.

### Fixed
- A panel or subscription path the router cannot use is refused; one that is already stored no longer keeps the panel from starting. A settings save with one invalid field changes nothing.
- A renewal is offered only with plans that have at least as many locations as the service. Before, a three-location service could be renewed at the price of a one-location plan.
- One Telegram user can open at most 8 orders in 10 minutes and 20 a day; asking for the same plan twice reuses the open order. The bot ignores more than 20 messages a minute from one person. Orders cancelled before a receipt are deleted after 30 days.
- A failed `azad backup` no longer empties an existing file with the same name.
- The team page said receipts also go to team members with a Telegram id. They never do.

### Changed
- `GET /api/backup` is now `POST /api/backup` with a password. `azad backup` with `AZAD_BACKUP_PASS` writes `.azb`; `.enc` and `.db.gz` files from older versions can still be restored.

## [2.7.1] - 2026-12-23

### Changed
- **`azad` menu is easier to scan.** Inside each section the numbers now run down the left column first and then down the right one. "NETWORK / SECURITY" is split by topic: panel domain + SSL, show domains and security, turn off 2FA and open the panel port on the left; subscription domain + SSL, remove subscription domain (right under it), WARP manager and diagnosis on the right. Option numbers of the later items moved (for example, "Subscription domain + SSL" is now 15); the `azad ...` sub-commands are unchanged.

### Removed
- The installer no longer carries the code that moved an install from the project's former name. Only a database that is already called `azad.db` is kept on re-install and update.
- README: the notes on how to release a version were taken out of both language sections; they were maintainers' notes, not user documentation.

## [2.7.0] - 2026-12-23

### Added
- **Online page, live numbers and device limit for customers on nodes.** The panel sends each client's device limit in the node's state (left out when 0, so a panel with no limits sends the same state as before). The agent stores it in its own database and runs the panel's limiter against its own core. It reports, in the same report as before: the addresses connected, speed per customer, the devices it holds and the ones it refused, and the customers newly blocked. The Online page and `/api/live` merge all of it with this server's own, and a row carries the node's name. A block on a node reaches the customer on Telegram through the existing notifier and its once-per-period throttle.
- The panel tells agents when an Online page is open (`watch` in the report reply). Only then does the agent ask its core for addresses and speeds, and it reports every 3 seconds instead of 10. With no page open a node costs nothing extra.
- What an agent sends is treated as untrusted: only the node's own customers are kept, addresses must parse, numbers are clamped, each user and each report is bounded, and data older than 45 seconds, from a switched-off node or from a deleted node is dropped.

### Changed
- The client form's note for a node inbound and the "Nodes do not have these yet" text on the Nodes page no longer claim that the device limit and the online page are missing.
- `ReplaceNodeState` stores the client's limit in the agent's database.

### Not done / limits
- The limit is per email, so a customer with accounts on two servers has a separate limit on each; there is no shared limit across servers.
- **Agents from before 2.7.0 must be updated** (the "Update" button on the Nodes page): they ignore the limit and send no addresses.
- The real core was used for the connection and for the rules; the second "device" over the limit was a made-up address, because the sandbox has one source address. The limiter against real traffic is tested in the `limit` package, not through a node. Not run on a real second server.

## [2.6.1] - 2026-12-23

### Changed
- **Settings are split into four tabs:** Panel and subscription, Security, Limits and routing, Bot and notifications. The first tab keeps the admin panel's fields and the subscription's fields apart with a heading each and a thin line between them; the security card is no longer on top. One Save button covers all tabs. The dashboard's security banner opens the Security tab.
- **`azad` menu:** separate items for the panel's domain + SSL and the subscription domain + SSL (email and an optional Cloudflare token are asked), removing the subscription domain, showing domains and security, turning off 2FA and removing the IP allowlist / listen address (the last two for a lockout). The old single "Setup or renew SSL" item is replaced by the first two.

### Fixed
- A certificate pair left from a removed subscription domain was still served on the subscription port and on TLS inbounds. It is now used only while a subscription domain is set, and `azad setting -sub-domain off` clears the pair as well.

### Not done / limits
- Same as 2.6.0: not tried in a real browser, Telegram, AWS or Cloudflare. The menu was run in a pseudo-terminal against a stub binary and a stubbed `cmd_ssl`, not with a real certificate issue.

## [2.6.0] - 2026-12-23

### Added
- **A separate domain for subscriptions.** New settings `sub_domain`, `sub_cert_file`, `sub_key_file`. Subscription links, direct links, the QR code, the Telegram mini app address and the inbound form hints use it; the panel domain stays on the panel port, the node install command and nodes. The subscription port and TLS inbounds use the subscription certificate when both files exist, else the panel's. `azad ssl --domain D --sub` issues and installs it, `install.sh --sub-domain D` does the same at install time, `azad setting -sub-domain/-sub-cert/-sub-key` sets it by hand.
- **Two-factor login (TOTP, RFC 6238) for the owner.** Enable and disable in Settings → Security. A code is accepted once; recovery codes (8, stored as hashes, each used once); guessing is limited per IP and overall; turning it off needs the password and a code. `azad setting -no-2fa` clears it from the server. Team members are not asked for a code.
- **Allowed IPs for the panel port** (`panel_allow`), checked on the raw TCP connection (before TLS, so a stranger does not see the panel certificate) and again at HTTP level. Loopback and the addresses of enabled nodes are always allowed. A list that would lock the requester out is refused. `azad setting -panel-allow`.
- **Panel listen address** (`panel_bind`) with a confirmation for loopback. The panel listener retries every 10 seconds if the address is not up yet, so the subscription listener keeps working. `azad setting -panel-bind`.
- **Refuse Iran on the server** (`block_ir`, off by default): `geoip:ir` and `domain:ir` to the blackhole, on this server and on nodes (node state `blockIr`, the agent restarts Xray when it changes).
- **Exposure warning.** The panel remembers which public addresses reached the panel port in the last 24 hours and warns when unknown ones did; a Security card in Settings lists the checks (panel exposed, panel open, allowlist working, 2FA off, panel without HTTPS, panel and subscription on one domain, subscription domain without its own certificate), and the owner sees a banner on the dashboard.

### Changed
- `azad setting -show` also prints the subscription domain and certificate state, the allowlist, the bind address and whether 2FA is on.
- The login page asks for the code after the password is right.

### Not done / limits
- **Not run:** a real browser, a real Telegram, real AWS, real Cloudflare, issuing a real certificate for the subscription domain, the end-to-end `install.sh` on a fresh server, and a first start on the production database.
- The cloud Security Group is the real first layer; the allowlist is the second.
- The exposure warning is evidence of what connected, not a scan from outside; it resets on restart.
- A node's outgoing address may differ from its registered host; add it to the allowlist by hand then.
- Team members have no 2FA. The TOTP secret is stored in the settings table, next to the password hash.
- `domain:ir` catches `.ir` names only; sites outside `.ir` hosted in Iran are not blocked.
- The internal tunnel / relay is not built.

## [2.5.1] - 2026-12-22

### Added
- **The installer asks "panel or node?"** When `install.sh` runs at a keyboard with no options, it first asks whether this server is a panel or a node. For a node it asks for the panel address and the node token (read without echo; both checked the same way as `--node-panel` and `--node-token`; plain `http://` needs the word `yes`) and for the release (Enter = latest; a number such as `2.5.0` becomes `v2.5.0`). On a server that is already a node, the saved address and token are offered and Enter keeps them. It does not ask when any option is given, with `--update`, on a server that already has a panel database, or without a keyboard (`curl … | bash` stays a panel install; use `--node-panel` and `--node-token` there).

### Not done / limits
- The questions are in English, like the rest of the installer. The installer itself was driven in a pseudo-terminal only for this question (the extracted function), not end to end on a fresh server.

## [2.5.0] - 2026-12-22

### Added
- **Node health on the Nodes page.** Each node shows one level (healthy / warning / problem; "off" when switched off) with the reasons: offline, core down (only when the node has inbounds), a reported error, disk over 90% (97% and more is a problem), memory over 90%, load above twice the core count, a version different from the panel's. The agent now sends CPU, memory, disk, load, server uptime, its own start time and the number of core restarts with every report (new `health` field of `POST /node/v1/report`; stored in the new column `nodes.health`). The panel clamps every number it receives. The numbers are owner-only; `GET /api/nodes/brief` (team members with the view right) carries only the level.
- **Update a node from the panel.** `POST /api/nodes/{id}/update` (owner only) asks the agent to install the panel's own release; the Nodes page has an "Update" button per outdated node and one for all. The agent takes the order from the answer to its next report, downloads `azad_linux_<arch>.tar.gz` and `checksums.txt` from the release of its installed repository, compares the SHA-256, extracts the binary, runs `azad version` and requires the expected number, then renames the old binary to `azad.old`, moves the new one in place and exits; the service (`Restart=always`) starts it. Nothing is replaced unless every check passed. The progress (queued, downloading, installing, restarting) and a failure's reason are shown on the page. A request is cleared when the agent runs the wanted version or reports a failure; a report that carries another request's id cannot end it. The agent refuses a version that is not a release number or is older than its own. New columns `nodes.update_to`, `update_id`, `update_state`, `update_err`.
- The panel says why an update cannot be asked: no release number (`dev` build), node offline, same version, node newer, an agent from before 2.5.0, a service that cannot write its binary, or one already running.

### Changed
- The node service installed by `install.sh` may now write `/usr/local/azad` (`ReadWritePaths`), which the update needs.
- The "Nodes do not have these yet" text on the Nodes page no longer claims a client has no shared quota across servers (true only for clients made by hand).

### Not done / limits
- **Agents from before 2.5.0 must be reinstalled once** (the install command again) before they can be updated from the panel: they cannot update themselves and their service unit makes `/usr` read-only. The page tells the owner.
- Only the agent is updated, not the Xray binary on the node.
- No Telegram alert when a node goes down or recovers; health is only visible on the page.
- The update downloads from GitHub, so the node needs to reach github.com. The checksum comes from the same release, so it detects a corrupted or incomplete download, not a compromised release.
- Real GitHub and a real node were not used: the tests use a local release server, a real Xray and a real agent over loopback. Not tried: a real systemd restart after an update.

## [2.4.1] - 2026-12-22

### Changed
- **The node install command pins the panel's release.** `install.sh` already installed a node from the same binary as the panel, but the command shown on the Nodes page took whatever GitHub calls latest, so a node could end up on a different version than the panel. The panel now sends its own version with the node info (new `version` field in `GET /api/nodes`, node create and new token), and the command carries `--version vX.Y.Z`. A panel built without a release number (`dev`) leaves the flag out, as before. `install.sh` refuses a `--version` with characters other than letters, digits, `.`, `_` and `-`.
- **The login page has the language and theme buttons**, like the rest of the panel; before, the language could only be changed after logging in, so a visitor with no stored choice saw Persian only. The "wrong username or password" and "too many failed attempts" messages are translated in the page instead of coming from the server in English. The three brand slogans stay as they are.

### Not done / limits
- The language of the login page is still Persian until the visitor chooses (or has chosen before); it does not follow the browser's language.
- Nothing checks that an already installed node and the panel run the same version; that comes with the node operations step (version check, update from the panel).
- Not tried on a real second server.

## [2.4.0] - 2026-12-22

### Added
- **Plans with locations and a quota shared across them.** A plan can list inbounds (on this server or on nodes); approving a purchase makes one client per location, all with one subscription id, one traffic limit and one expiry. New columns `plans.inbound_ids` and `clients.shared` (added automatically at start-up; existing plans and clients are unchanged: no locations means the default inbound as before, and not shared means a separate quota).
- The used traffic of a shared group is the sum over its rows, so `xray.Eligible`, the node state, the subscription and the over-quota job all switch every location off together. A client carries `shared`, `groupUsed`, `groupSize` and `lead` (the first row; customer-level Telegram warnings, and the bot and mini-app lists, use it, so a customer gets one message and sees one service).
- Editing a shared row (limit, expiry, on/off, note, Telegram id, device limit) and resetting its usage apply to every row; a live restart follows if any of them runs on this server. A renewal renews the rows the customer has. Approving a plan whose location is off or gone fails as a whole and leaves the order in review.
- The subscription shows the shared limit once in `Subscription-Userinfo` instead of once per row.
- Plans page: ticking locations in the plan form; a "shared ×N" tag on client rows.

### Not done / limits
- The cut-off is as exact as the sampling: node traffic is batched every 10 seconds.
- A location added to a plan after the sale does not reach earlier customers, and a renewal does not add it.
- The Telegram bot's plan list does not show the locations yet. Clients made by hand with one subscription id keep separate quotas (the API accepts `shared: true` at creation, the form has no switch for it).
- Not tried on a real second server.

## [2.3.0] - 2026-12-22

### Added
- **Routing profile in the subscription** (Settings → Routing in the subscription; off by default). With it on, every subscription response carries a `Routing: happ://routing/onadd/<base64>` header: Iranian sites and IPs direct, advertising and malware/phishing blocked, plus three custom lists (direct / always through the proxy / blocked), the geo file addresses and the domestic DNS. The browser page of a subscription gets an "Apply routing" button for Happ. New package `internal/routing`; new settings `routing_on`, `routing_ir`, `routing_ads`, `routing_malware`, `routing_direct`, `routing_proxy`, `routing_block`, `routing_geoip`, `routing_geosite`, `routing_dns` (and `routing_rev`, set by the panel).
- Entries are validated when saved (domains, `geosite:` tags, https geo addresses, an IP for the resolver), the finished header may not exceed 6000 bytes, and `LastUpdated` in the profile moves only when a routing value really changed, so apps can tell the profile is newer.
- Which apps read it: Happ and INCY, according to their own documentation. Hiddify, v2rayNG, Streisand and other apps ignore the header; the subscription body is unchanged for them. **Not tried in a real app.** The default geo files are `Chocolate4U/Iran-v2ray-rules` (tags `geosite:ir`, `geoip:ir`, `geoip:private`, `geosite:category-ads-all`, `geosite:malware`, `geosite:phishing`, `geosite:cryptominers`, `geoip:malware`, `geoip:phishing`, as listed in that project's README); the default domestic DNS `178.22.122.100` is a public Iranian resolver chosen without testing it from Iran, so check it.

## [2.2.0] - 2026-12-22

This section also carries what 1.2 to 2.1 changed: those releases were collected under "Unreleased" and never given their own headings.

### Changed
- **Panel login has two kinds of account now.** The owner (setting `username`) can do everything. Team members (below) get a subset. Sessions of the old format stop working: everybody signs in once more after the update. Changing the owner password still signs everyone out, team members included.
- The panel's content security policy gains `connect-src 'self' https:`. The SNI test opens `https://<site>/` from the browser to time it, and the browser refuses that without this. Scripts are still limited to `'self'`.
- **Purchases are the owner's alone.** Receipts in Telegram go to the owners only, only an owner can approve or reject (panel and bot), and the panel's Orders and Plans pages and APIs refuse every team account. A team account's Telegram id is no longer used for receipts. Existing team accounts that had the old *approve purchases* right lose it: the panel strips the word `orders` from their rights each time it starts, so restoring an old backup cannot bring it back. The setting `notify_staff` is gone (nobody else approves, so there is nothing to report).
- Xray and the database can no longer drift apart silently. When a live add/remove fails and its fallback restart fails too (or an edit is saved but the restart is refused), the manager is marked out of sync and the watchdog retries the restart: after 15 s, doubling up to 10 min, with one message to the admins per streak of failures. A successful restart clears the mark. Before, that case was only written to the log and the comment said the watchdog would fix it, which it did only when the core was not running at all.
- New subscription link (🔗 on a client row, `POST /api/clients/{id}/rotate-sub`). The old link stops working at once; all clients of the same customer (same subscription id) change together; the proxy connection and UUID are untouched, so nobody is disconnected. A customer with Telegram and a public address gets the new link as a message; otherwise the panel shows the new link and QR so you can pass it on.
- Backups are checked before they are trusted. `azad restore --check FILE` (also in the menu: "Check a backup file") unpacks into a temporary file and runs SQLite's integrity check, migrates it to the current schema, counts rows and requires the admin login and session secret to be present; the running service is not touched. `azad restore FILE` now does this check first and only then stops the service, and starts it again if the restore fails; before, the service was stopped first and could stay stopped after a bad file. The daily backup is checked right after it is written: an unusable one is deleted (so it cannot push a good one out of the newest 7) and the admins are told.
- Traffic counters are read without `statsquery -reset`. Before, a read whose answer was lost (timeout, parse error, panel killed before the sampler wrote to the database) took that traffic with it, and every Xray restart lost the bytes since the last sample. The panel now reads the absolute counters, keeps the previous reading and bills the difference; a counter that goes down means the core restarted and its whole value is new. The counters are read once more just before the core stops. Not covered: the reference reading is kept in memory, so a panel crash while Xray survives can still miss bytes (see `docs/ROADMAP.md`).
- Login limit and subscription fetch log behind Cloudflare or another reverse proxy: new setting `trusted_proxies` (IPs or CIDR ranges, for example the list at cloudflare.com/ips). `CF-Connecting-IP`, `X-Forwarded-For` (first entry from the right that is not a trusted proxy) and `X-Real-IP` are read only when the TCP peer is in that list; from any other peer headers are ignored. Empty (the default) keeps the old behaviour. Before, every visitor looked like one proxy address, so five wrong passwords from anyone locked everybody out.
- `docs/ROADMAP.md`: what comes next and what each later item needs before it is worth starting.
- `azad` menu (`azad.sh`) rewritten. Numbers now run 1–14 in the order they are shown (0 = Exit); before, 10 was listed before 5 and 14 before 13. The menu is one continuous box with section rows instead of separate tables, every line is the same width (71 columns) and aligned. Items are registered once (`m_item`), so numbers and the dispatch cannot drift apart. After every command the menu prints `✔ <name>: done` or `✘ <name>: failed (exit code N)`, then waits for a key with `Press any key to continue ...` (read from `/dev/tty` only when it can be opened, so piped runs never hang). Each action runs in a subshell, so an `exit` inside a command no longer closes the menu; the exception is a successful uninstall. Tested in a pseudo-terminal with stubbed `systemctl`/`journalctl`; not run against a real install.
- The panel root now serves the new UI (Preact + htm vendored in the binary: no CDN, no build step). It has a sidebar, dark/light theme, Persian (RTL) and English, toast and confirm dialogs instead of `alert`/`prompt`, and a dashboard with CPU, RAM, storage, load, network speed and online users. All URLs are relative, so it works under the random base path.
- WARP never worked on servers without IPv6 (typical on AWS): the Cloudflare endpoint name has an A and an AAAA record, Xray's WireGuard outbound could pick the AAAA one, and every handshake failed with `sendto: network is unreachable`. That is also why creating the account again never helped, and why it "sometimes" worked. The endpoint is now resolved to its IPv4 address when the config is built (the last good address is reused when DNS fails), for the Xray outbound, the WARP test and the system tunnel config. Found with the WARP test on the reported server.
- A restart now fails with Xray's own reason when the core dies right after starting (a busy port, a WireGuard/WARP outbound that cannot start). Before, `Restart` returned success as soon as the process existed, so the panel showed WARP as enabled while Xray was down. Enabling WARP then rolls back as before, and the WARP page shows a warning with the reason while WARP is on but Xray is not running. I could not reproduce "WARP does not turn on again after turning it off" without the server's message; if it still happens, the error text on the WARP page (or the last lines of `xray.log`) is what is needed. The WARP profile is now read from the same data directory as the rest of the panel's files.
- Settings: text areas (payment details, support text) had no text colour and were black on the dark theme.
- The receipt fallback message for admins showed a literal `\n` instead of a line break.
- The login screen shows the three slogans again (they were only in the removed old page); `TestAuthAndCSRF` checks them in the UI script.
- The old single-file panel (`legacy.html`) and its code are removed. Every page now lives in the new UI: dashboard, inbounds with clients, online users, ad blocker, plans, orders, WARP and settings (including backup download).

### Added
- **Maker credit.** The maker is shown as **MedyaIT** (`www.medyait.com`) and the author as "Saeed" in English text and "سعید" in Persian text, never with a surname. It appears on the panel's login page and at the bottom of its menu (a link that opens in a new tab), in the bot's welcome message, the installer banner, the start-up log line, `assets/banner.svg` and the header of every source file. `brand.Company`, `brand.Website`, `brand.Author`, `brand.AuthorFA` hold the values. (`assets/banner.png` is a picture and still shows the old lowercase name until it is exported again from the SVG.)
- **Bilingual README.** `README.md` now holds the Persian text first and the full English text after it, in one file with jump links between the two parts; the English WARP text was replaced by a Persian section in the Persian part.
- The release workflow rejects any surname written after the author's first name, in English or in Persian, with a space, an underscore, a zero-width joiner or nothing in between. A test fixture that used a username built that way was renamed.
- **SNI test links** (panel → SNI test → "Test link for someone in Iran"). The owner makes a link with a name, a lifetime (1 to 30 days) and, if wanted, a list of sites, and sends it to a person inside Iran. That person opens it, presses one button and the page tests the sites from their own browser and sends the result back. No account, nothing to type, nothing to install. The owner gets the result in the panel (new "Latest tests" table: date and time, who, operator and AS number, how many sites opened) and as a Telegram message (Persian date, Tehran time, best three sites). Nothing a visitor sends is ever applied to an inbound; the owner still picks and applies.
- **The operator is guessed from the visitor's address.** A table of Iranian address ranges per AS number (about 3,600 ranges from 589 AS numbers, `internal/geo`, source ipverse/asn-ip) is embedded in the program, so no address is sent to a third party. The well-known networks get their names (Hamrah-e Avval, Irancell, Rightel, TCI, Shatel, HiWeb, Asiatech, Pars Online, MobinNet, Respina, Afranet); every other Iranian network is "other" with its AS number. The visitor can correct the guess from a list. Team members get the same guess prefilled on their own SNI page. `scripts/update-iran-asn.sh` rebuilds the tables.
- A test sent from a public address outside Iran (a VPN, a proxy, someone abroad) is stored and shown, marked "outside Iran", and is left out of the ranking. A private address (the panel behind a proxy that is not listed under `trusted_proxies`) is not judged: the report is counted and the network shows as unknown.
- The link is narrow on purpose. It lists the sites fixed when it was made and refuses any other; it expires and can be cancelled or deleted (results it already sent stay); at most 6 tests per address per hour, 300 tests per link, 50 links, 20 wrong links per address in 5 minutes. It lives on the public listener (the subscription port) under `/t/<token>`, so the panel's secret path is not revealed to testers. The page runs under a strict policy: no inline script or style, scripts only from itself.
- Database: `sni_links` table; `sni_reports` gets `link_id`, `asn`, `foreign_ip` (added on start, old rows keep neutral values).
- New API (owner): `GET/POST /api/sni/links`, `POST /api/sni/links/{id}/revoke`, `DELETE /api/sni/links/{id}`, `GET /api/sni/runs`. `GET /api/sni` also returns the guess for the caller. Public: `GET /t/{token}`, `GET /t/{token}/info`, `POST /t/{token}/report`, `GET /ta/{file}`.
- Tests: geo tables and lookup, link lifecycle and limits, a full visitor-to-owner flow with real HTTP, five negative controls (foreign ranking, site list, expiry and cancel, per-address limit, header), the owner UI and the visitor page in jsdom, Persian calendar conversion against known dates.
- **Team accounts** (panel → Team). Three rights: *SNI test*, *view status* (dashboard, inbounds, online users; no UUID, subscription link or Reality private key), *manage clients* (everything about clients, includes view; no inbound or panel settings). Purchases, receipts and plans are not a right: only the owner has them. The owner creates accounts, sets passwords, links a Telegram id, switches an account off (its open sessions end at once) or deletes it. A member can change their own password. Every change a member makes, and every login, goes to an activity log (newest 5000 kept) shown on the Team page.
- **Nodes: more servers, one panel** (panel → Nodes). The owner adds a node, gets a one-time token and an install command (`install.sh --node-panel URL --node-token TOKEN`, or `azad node`) and runs it on another server. An inbound is created on "this server" or on a node (it cannot be moved later). The node's agent pulls what it must serve with a long poll, so a new customer, a deleted one, an expiry, a quota that ran out and an edited inbound reach the node within about a second; clients are added to and removed from the node's running core without a restart, and the core restarts only when the inbound itself changes. The agent reports traffic in numbered batches that the panel counts exactly once, even when an answer is lost, and reports whether its core runs, the core version and its last error. The subscription, the direct link and the QR of a client on a node use the node's address and a name that starts with its flag and name. The same port may be used on two servers. Inbounds on nodes: Reality or no security (no certificate on a node). Not built: plans with locations, quota summed across nodes, device limit and online page for node clients, ad blocker and WARP on nodes, drain and remote update. Details and gaps: `docs/MULTINODE.md`. Tested with a real Xray as the agent's core over loopback; not tried on a second real server.
- Database: `inbounds.port` is no longer unique on its own but per server (`UNIQUE(node_id, port)`); the first start of 2.1.0 rebuilds the table to drop the old constraint, keeping ids, clients and the id counter. A `nodes` table and `inbounds.node_id` are added.
- New API: `GET/POST /api/nodes`, `PUT/DELETE /api/nodes/{id}`, `POST /api/nodes/{id}/token` (owner), `GET /api/nodes/brief` (view right: names and online state, no addresses), and the agent endpoints `GET /node/v1/sync`, `POST /node/v1/report` (node token). `GET /api/inbounds/hints?node=ID` suggests a port that is free on that node.
- **SNI test** (panel → SNI test). The server is on AWS and cannot see the network in Iran, so team members run the test in their own browser: each site is requested three times, the time to the first response is recorded, and the result goes to the panel with the member's network name. The server adds what a browser cannot see: TLS 1.3 and h2 (checked from the server, cached for 6 hours). The owner sees all results side by side (success rate, median time, who tested, on which networks, server verdict), sets sites aside, and puts a site into a Reality inbound with one button (the target and SNI change, Xray restarts, and the old values come back if Xray refuses). A site that opens in the tester's browser is not blocked on that network; it does not prove that Reality through this server works, and the page says so. Repeat requests to one site may reuse a connection, which makes later timings lower than the first.
- `docs/MULTINODE.md`: what the node phase does and does not do in 2.1.0, where it differs from the first design, and the design itself with its order of work and costs.
- Online users page (`GET /api/online`): everyone connected right now with each source IP, how long ago it was seen, speed, usage and device count. An app name and OS are shown next to an IP only when that same IP downloaded the subscription (the panel now remembers the last User-Agent per subscription and IP; it is a guess, not a measurement). Xray itself cannot see a phone model or device type.
- Device limit per client (`ipLimit`, 0 = unlimited) and a default for new clients (`default_ip_limit` setting; the bot uses it too). A "device" is one source IP; IPv6 addresses are folded to their /64. The first addresses keep the slots; an extra address is blocked with a source-IP routing rule added to the running core (no restart, existing connections stay open until they close). A slot is kept for 60 seconds after its address goes quiet; a blocked address is let back in as soon as a slot is free, and stale blocks expire after 10 minutes. The core drops the rules when it restarts, so the limiter re-installs them. Needs the `RoutingService` API, which the generated config now enables (restart Xray once after the update).
- Pages moved into the new UI: plans (add, edit, show/hide, delete), orders (approve/reject with confirmation), settings (panel, subscription, certificate, bot, device limit; only changed keys are sent; offers a panel restart when needed), WARP (marked experimental) and backup download. "Reset usage" is available on every client row.
- New inbound dialog in the new UI (no more jump to the old panel): pick a preset (Reality, WebSocket + TLS, gRPC + TLS, or Advanced), then fill a short form with a suggested free port. The same dialog edits an inbound; after creating one it opens "add client" for it. WebSocket and gRPC presets stay disabled until the server has a certificate.
- Reality target scan (`POST /api/reality/scan`): checks a site from this server for TLS 1.3, ALPN h2, certificate issuer and expiry, chain size and latency, and marks it feasible or not. "Find a good target" scans a built-in list of well-known sites and lists the working ones, fastest first. Targets that resolve to private, loopback, link-local or other reserved addresses are refused.
- Ad blocker page: update the ad list on demand or weekly (`adblock_auto`), choose the source (Loyalsoldier: about 217k ad domains; official v2fly: about 900; the Xray download ships about 900), see what is installed, go back to the installed data, and add your own blocked sites (`example.com`, `full:`, `keyword:`). A download is checked against its published sha256, parsed, tested with `xray run -test` and installed with a rollback if Xray does not start.
- New inbounds are refused up front when another program already listens on the port (HTTP 409 with the port number), and a Reality `dest` without a port gets `:443`.
- Ad blocker: a switch on the dashboard (`adblock` setting) routes `geosite:category-ads-all` domains to the blackhole outbound, so ads and trackers never use a client's traffic quota. Xray restarts when it changes.
- Inbounds page in the new UI: summary cards, inbound table with expandable client rows, enable switches, traffic and expiry, add and edit client, delete, and a QR/link dialog.

- Telegram notifications to customers (only clients that carry a Telegram id, i.e. bought through the bot): expiry warning 3 days and 1 day before (with a renew button), quota warning at 80% (at 100% the existing message is used), and a note when an extra device was blocked (at most once an hour per client). Each notice is remembered in the new `notices` table, tied to the situation (for expiry, the expiry date), so it is sent once; renewing, resetting usage or deleting the client clears it. Switches in Settings: `notify_expiry`, `notify_quota`, `notify_blocked` (on by default).
- Telegram alerts to the bot admins: Xray down, Xray failed to restart, backup failed; at most one per kind per hour (`notify_admin`).
- Telegram Mini App on the public (subscription) listener under a random path (`tg_app_path`, created on first start; the full URL is shown in Settings). Needs the bot token, a server domain and a certificate. Customers: their services with usage and expiry, copy link, QR, renew, buy a plan, order history. Bot admins: overview, approve/reject orders, clients (search, enable/disable, +30 days, reset usage, device limit, new service) and online users. Every request carries Telegram's `initData`, which the server verifies each time (HMAC-SHA256 with the bot token; customers 24 hours, admins 2 hours); admins must be in `bot_admin_ids`. No cookies, no CDN. The admin API of the mini app reuses the panel handlers; settings, WARP, backup, restart and inbound editing are not exposed. Switch: `tg_app_enabled`.
- The bot sets the chat menu button and a menu button to open the Mini App (`setChatMenuButton`, retried every 5 minutes if it fails).
- Plan purchase moved into the service layer (`Service.CreateOrder`), so the bot and the Mini App use the same checks (plan active, renewed client belongs to the buyer, one pending order per user). The payment instructions are still sent to the buyer in the bot chat, and the receipt photo is still sent there.
- Settings page: "Telegram notifications" and "Telegram mini app" cards.
- WARP test (`POST /api/warp/test`, "Test WARP" button): starts a throw-away Xray core with the stored WARP profile on a local SOCKS port, fetches Cloudflare's trace page through it (once by address, once by name) and reports the exit IP, country, `warp=on|plus|off`, whether DNS works through the tunnel and, when it fails, the step that broke (endpoint cannot be resolved, Xray rejects the config, core stops at once, or nothing comes back through the tunnel) with the endpoint addresses and the core's WireGuard log lines. It does not touch the running core. "Turn on WARP" now runs this test first and does not turn WARP on when it fails (a dead tunnel cuts the internet of every user routed through it); "Turn on anyway" is offered. Not yet run against the real Cloudflare network.
- Telegram admin link: `bot_admin_ids` accepts the numeric id or a `@username` (also a t.me link), separated by commas (also the Persian one), semicolons, spaces or new lines, and Persian or Arabic digits. Before, a `@username`, a Persian digit or a Persian comma was silently dropped and nothing told you. The panel now refuses an entry it cannot read and names it. A `@username` is replaced by the numeric id the first time that account writes to the bot or opens the mini app (the bot says so), so a username that changes hands later cannot take over. `/id` now also says whether you are an admin.
- Settings: "Test admin connection" checks the bot token (shows the bot's @username) and sends a message to every admin, with Telegram's real error explained: "chat not found" means that person never pressed Start in the bot (or the id is wrong), "blocked", wrong token, no route to Telegram. Usernames still waiting for their first message are listed.
- Reports of changes made by the manager: when volume, expiry, on/off, device limit or usage reset of a service is changed in the panel or the mini app, or the service is deleted, the customer gets a Telegram message listing what changed (`notify_changes`, on by default). `notify_audit` (off by default) sends the same list to the admins as a log. Changing the volume also re-arms the 80% warning, and a usage reset re-arms only that warning (before, it also repeated the expiry warnings).

### Fixed
- WARP dead end: when a `wgcf-profile.conf` was on disk without a `client_id` (wgcf never stores one), the page said "not created" and the create button answered "WARP profile already exists; remove it from the server". The panel now fetches the `client_id` from the Cloudflare API (`GET /v0a1922/reg/{device_id}`), appends it to `wgcf-account.toml`, and repairs such a profile in place; a new account gets it right after `wgcf generate`. The WARP page shows why a profile is unusable, offers "Repair account", and has a "Delete account" button (`DELETE /api/warp`) that switches WARP off, restarts Xray if needed and removes the wgcf files. Not yet tried against the real Cloudflare API.
- Editing a client's note, device limit or other fields no longer restarts Xray (and drops everyone's connections); a restart only happens when the client's eligibility or inbound changes.
- New inbounds were created disabled when the request had no `enable` field (the old panel sent `enable: undefined`). A missing `enable` now means enabled on create and "keep as is" on edit; an explicit `false` is respected.
- Dashboard charts are drawn as smooth curves with an area fill instead of jagged polylines.

### Tests
- Nodes: `TestOldDatabaseGetsPerNodePorts` (an old database with clients, deleted ids and a unique port is rebuilt without losing anything), token and batch tests in the store, `TestTokenIsRequiredAndWrongOnesAreRateLimited`, `TestSyncSendsOnlyThisNodesEligibleClientsAndWaitsForChanges`, `TestReportCountsEachBatchOnce`, `TestAgentResendsALostBatchWithoutDoubleCounting` (the panel applies a batch and the answer is dropped), `TestAgentRenumbersWhenThePanelIsBehind`, `TestNodeCRUDRulesAndSubscription`, and `TestNodeEndToEndWithRealXray` (panel, agent with its own Xray, a real client sending traffic through the node: online state, traffic counted once, live add and remove without a restart, an edited inbound, a disabled node). Each rule was also checked by breaking it on purpose and watching the test fail.
- Purchases: `TestOnlyTheOwnerDecidesPurchases`, `TestTeamMembersNeverHandleReceipts`, `TestOnlyOwnersApproveOrders`, `TestOldOrdersRightIsDroppedOnOpen`.
- Admin link and change reports: `ParseAdmins`/`BindAdmin` tests, `TestAdminListAndConnectionTest`, `TestMiniAppBindsAdminByUsername`, `TestManagerChangesAreReported`, the bot binding test, notifier tests for change messages, and `TestStartReportsACoreThatDiesAtOnce` (real Xray, busy port). WARP test: probe tests with a real core (works, dead tunnel, broken config), `TestWarpTestEndpoint`, `TestPinIPv4` and `TestWarpEndpointIsPinnedToIPv4` (fails without the fix).
- Phase 6: `internal/notify` (8 tests: once-only notices, 3-day then 1-day, renewal re-arms, 80% quota, blocked-device rate limit, admin alert rate limit, switches), `internal/tgapp` (initData signature, age limits, tampering), `TestOnBlockIsCalledOncePerNewBlock`, store tests for `notices` and `OrdersFor`, and `TestMiniApp` (page and framing headers, user/admin separation, no leak of other customers' links or QR, order creation, admin approve/reject).
- `TestFetchClientID` and `TestFetchClientIDErrors` (local fake API) and `TestWarpRepairAndReset` (the exact reported state: profile on disk, no `client_id`).
- `internal/limit` tests the limiter without a core (third device blocked, slot freed, IPv6 /64 folding, restarted core, limit removed or lowered, stale blocks). `TestLiveBan` runs real Xray and checks that a source-IP ban blocks only that user from that IP, can be removed, and leaves the control port working.
- Store tests for the `ip_limit` migration of an old database and the subscription User-Agent log; tests for the User-Agent parser.
- New packages `internal/adblock` and `internal/scan` have their own tests (protobuf reader, custom list rules, update with rejection and rollback, redirect policy; scan against local TLS 1.3/1.2/no-h2 servers and the private-address guard). `TestAdblockUpdateLive` and `TestCheckAssetsLive` run the whole update against a real Xray (CI sets `ADBLOCK_TEST_DAT`).
- Web tests for default enable, port in use, the scan endpoint and the ad blocker endpoints.
- `TestPanelUIUnderBasePath` checks the page and its assets under a base path, that `legacy.html` is gone, and that nothing is served outside it.
- `TestWithAdBlock` checks that the ad rule is inserted right after the bittorrent block.

## [1.1.1] - 2026-12-19

### Fixed
- Newly created or renewed clients are now added to the running Xray core. `xray api adu` was given an incomplete inbound document (no `port`, and no `decryption` for VLESS), built nothing, yet exited with status 0, so the failure was never detected and the user could not connect until the core was restarted.
- `AddUser` and `RemoveUser` now verify Xray's own result summary instead of trusting the exit status, and fall back to a full restart when a live change did not apply.
- `azad ssl` and `azad doctor` no longer mistake an IPv4-mapped answer (`::ffff:a.b.c.d`) for an AAAA record, which blocked certificate issuing for domains that only have an A record.

### Tests
- The live Xray test now asserts that adding a user to a missing inbound, or with a duplicate email, returns an error.

## [1.1.0] - 2026-12-18

### Added
- Cloudflare WARP management integration, including profile provisioning through the pinned `wgcf` utility.
- Xray WireGuard outbound support with per-inbound WARP routing controls.
- Independent system WireGuard management using an isolated `azad-warp` interface and explicit non-default routes.
- Additive SQLite migration for the inbound TLS fingerprint field, preserving existing records.
- Configurable TLS fingerprint selection for Reality links.
- Telegram polling startup handling that clears a previously configured webhook without dropping pending updates.

### Changed
- Updated project attribution to `Saeed`.

### Notes
- This release does not claim a completed x-ui-equivalent redesign of the client editor, plans editor, dashboard, or subscription-link sidebar. Those remain planned UI work and will be recorded in a later release when implemented and tested.
- Existing database, clients, plans, orders, and support records are intended to remain in place during upgrades; always retain a backup before upgrading.

[1.1.1]: https://github.com/medyait/azad/releases/tag/v1.1.1
[1.1.0]: https://github.com/medyait/azad/releases/tag/v1.1.0
