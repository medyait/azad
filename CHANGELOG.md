# Changelog

All notable AZAD changes are documented here. This project follows Semantic Versioning (`MAJOR.MINOR.PATCH`).

## [Unreleased]

### Changed
- `azad` menu (`azad.sh`) rewritten. Numbers now run 1–14 in the order they are shown (0 = Exit); before, 10 was listed before 5 and 14 before 13. The menu is one continuous box with section rows instead of separate tables, every line is the same width (71 columns) and aligned. Items are registered once (`m_item`), so numbers and the dispatch cannot drift apart. After every command the menu prints `✔ <name>: done` or `✘ <name>: failed (exit code N)`, then waits for a key with `Press any key to continue ...` (read from `/dev/tty` only when it can be opened, so piped runs never hang). Each action runs in a subshell, so an `exit` inside a command no longer closes the menu; the exception is a successful uninstall. Tested in a pseudo-terminal with stubbed `systemctl`/`journalctl`; not run against a real install.
- The panel root now serves the new UI (Preact + htm vendored in the binary: no CDN, no build step). It has a sidebar, dark/light theme, Persian (RTL) and English, toast and confirm dialogs instead of `alert`/`prompt`, and a dashboard with CPU, RAM, storage, load, network speed and online users. All URLs are relative, so it works under the random base path.
- WARP never worked on servers without IPv6 (typical on AWS): the Cloudflare endpoint name has an A and an AAAA record, Xray's WireGuard outbound could pick the AAAA one, and every handshake failed with `sendto: network is unreachable`. That is also why creating the account again never helped, and why it "sometimes" worked. The endpoint is now resolved to its IPv4 address when the config is built (the last good address is reused when DNS fails), for the Xray outbound, the WARP test and the system tunnel config. Found with the WARP test on the reported server.
- A restart now fails with Xray's own reason when the core dies right after starting (a busy port, a WireGuard/WARP outbound that cannot start). Before, `Restart` returned success as soon as the process existed, so the panel showed WARP as enabled while Xray was down. Enabling WARP then rolls back as before, and the WARP page shows a warning with the reason while WARP is on but Xray is not running. I could not reproduce "WARP does not turn on again after turning it off" without the server's message; if it still happens, the error text on the WARP page (or the last lines of `xray.log`) is what is needed. The WARP profile is now read from the same data directory as the rest of the panel's files.
- Settings: text areas (payment details, support text) had no text colour and were black on the dark theme.
- The receipt fallback message for admins showed a literal `\n` instead of a line break.
- The login screen shows the three slogans again (they were only in the removed old page); `TestAuthAndCSRF` checks them in the UI script.
- The old single-file panel (`legacy.html`) and its code are removed. Every page now lives in the new UI: dashboard, inbounds with clients, online users, ad blocker, plans, orders, WARP and settings (including backup download).

### Added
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
