# AZAD roadmap

Written against the code as of 2.19.0 (SQLite, Xray on this server and on nodes, Telegram bot, team accounts). Each item says what problem it
solves, what it costs, and what has to be true before it is worth starting. Anything marked *unverified* is a
guess that needs a real measurement first.

## Done in 1.4.5

- Traffic counters are no longer read with `statsquery -reset`. A failed read, or a crash between read and
  database write of the sampler, used to lose that traffic. Now the absolute counters are read, the previous
  reading is kept, and a counter that went down means "the core restarted". The core's last counters are read
  once more just before it is stopped, so a restart does not lose the traffic since the last sample.
- Client IP behind a proxy: `trusted_proxies` setting. Headers are believed only from those peers; without the
  setting nothing changes.

## Done in 1.5.0: make what exists trustworthy

1. **Dirty flag for live changes.** A restart that fails marks the manager out of sync; the watchdog retries
   with a growing pause and tells the admins once. (In-memory only on purpose: the panel always rebuilds the
   core from the database when it starts, so a crash is already healed at start-up.)
2. **Revocable subscription links.** One button per client; the whole customer moves to a new id.
3. **Backups you can trust.** `azad restore --check`, a check before every restore, and a check of each daily
   backup.

## Done in 2.0: team accounts and the SNI test

- Staff accounts with three rights (SNI test, view status, manage clients) and an activity log. Purchases,
  receipts and plans are the owner's alone (in 2.0.0 there was a fourth right, "approve purchases"; 2.1.0 removed
  it and strips it from existing accounts when the panel starts).
- The SNI test: team members test sites from their own network in Iran, the owner compares the results and puts
  the best into a Reality inbound.
- Design for the multi-node phase: `docs/MULTINODE.md`.

## Done in 2.1: nodes

- Other servers run `azad node` and serve inbounds for the panel; one subscription lists connections on all of
  them; traffic of each node is counted once; a client is added to or removed from a node's running core
  without a restart. What is built, what is not, and where it differs from the design: `docs/MULTINODE.md`.

## Done in 2.2: SNI test links

- The owner makes a link, a person in Iran opens it and presses one button; the result comes back with date, time
  and a guess of the operator (embedded Iranian address table, no third party). See `CHANGELOG.md`.
- Still open: the guess is by AS number, not by city or by mobile/home line; a test from a phone on Wi-Fi at home
  and one on mobile data are different networks that the page cannot tell apart except through the AS. The table is a
  snapshot (`scripts/update-iran-asn.sh`). Nothing is applied automatically, on purpose.
- Not tested on a real network: a real visitor in Iran, a real browser, Telegram delivery, the page under Cloudflare.

## Done in 2.3: routing profile in the subscription

- One switch in the settings sends a routing profile (Iran direct, ads and malware blocked, custom lists) with every subscription. Only Happ and INCY read it, per their documentation; other apps ignore it.
- Still open: nobody has run it in a real Happ yet (format and geo tags are from documentation); the default domestic DNS and geo file address are untested from inside Iran; apps that ignore the header (Hiddify, v2rayNG, Streisand) get nothing. Per-app profiles for those would need a test with each app. A sing-box or Clash-format subscription would carry routing for the apps that read those formats, but is not built.

## Done in 2.4: plans with locations, quota shared across nodes

- A plan names its locations; a purchase makes a client on each, with one subscription link and one shared quota and expiry. Editing, reset, renewal and Telegram warnings act on the whole group.
- Still open: nobody has run it with a real node (loopback and a real Xray only); the cut-off follows the 10-second batches of node traffic; adding a location to a plan does not reach earlier customers; no "customer picks one location" mode; the bot's plan list does not show locations.

## Done in 2.5: node health, update from the panel

- The Nodes page shows a health level with reasons and the agent's CPU, memory, disk, load and uptime; the owner can update an outdated agent (and all of them) from the panel. The agent checks the release's SHA-256 and the new binary's version before it replaces itself.
- Still open: agents from before 2.5.0 need one reinstall; Xray itself is not updated; no Telegram alert when a node goes down; no real GitHub download, no real systemd restart, no real second server was used in the tests.

## Done in 2.6: security package

- A separate subscription domain with its own certificate, 2FA (TOTP) for the owner, an IP allowlist and a bind address for the panel port, an optional Iran block on the server and on nodes, and a warning when the panel port looks open. Details and limits are in the README and the changelog.
- Still open: real-world checks (browser, Telegram, AWS, Cloudflare, a real certificate for the subscription domain); 2FA for team members; a real probe from outside instead of "who connected"; panel port and subscription port both behind the same IP remain visible to a scan of the server.
- **The internal tunnel / relay is not built.** Decide first what it is for: hiding the foreign IP, surviving a cut of international internet, or speed. Each needs a different design, and a real Iranian VPS is needed to test any of them.

## Done in 2.7: online page and device limit on nodes

- Node customers show on the Online page and in the live numbers; the node enforces the device limit on its own core and reports blocks, which reach the customer on Telegram like a local one.
- Still open: the limit is not shared across a customer's servers; agents before 2.7.0 must be updated; only the real core with one real source address and a fake second address was used in the tests, so a node with two real devices has not been seen; no real second server.

## Done in 2.8: security review

- The whole code was read as an attacker would and every confirmed finding fixed; the list is in `CHANGELOG.md`. Each has a test that states the rule (`internal/web/hardening_test.go`, `internal/store/hardening_test.go`, `internal/xray/users_test.go`), so a later change cannot quietly undo it.
- Still open, on purpose listed here: the panel and Xray run as root; the CI actions are pinned by tag, not by commit; `acme.sh` is fetched unpinned; an inbound without TLS or Reality can still be created.

## Done in 2.9: signed releases and node operations

- Releases signed with an offline Ed25519 key; checked by `azad update`, the installer and the node's self-update. **Starts only after the owner runs `scripts/sign-release.sh keygen`.**
- Drain a node, update Xray on a node, Telegram alert for a node that is down.
- Still open: a first install is not protected (the script comes from GitHub); the Xray download is checked against a digest from the same place; no real GitHub release has been signed yet; none of this has run on a real second server.

## Done in 2.10: sellers and the receipts channel

- Seller links, a traffic wallet fed by a percent of approved sales, seller pages in the bot, gifts, a monthly sales alert, a private receipts channel.
- Still open: nothing has run against real Telegram; a seller can open a second account, use their own link and so buy at a discount equal to their percent; wallet accounts use one inbound only; a paid renewal drops what was left of a top-up; no money settlement (commission is traffic only).

## Done in 2.11: bot menu and test account

- New bot menu, price list, service card with single configs, installation guides editable in the panel, a free test account (off by default), `azad ssl` with `ec-384`.
- Still open: nothing has run against real Telegram or a real browser; `ec-384` has not been issued by the real Let's Encrypt from this code; several Telegram accounts can use up the daily test quota; the test quota is enforced by the 15-second job, so a fast line can pass 500 MB; `acme.sh` is fetched unpinned, which is how the `ec-256` break arrived without a release here.

## Done in 2.12: users on locations, WARP on nodes

- The owner chooses each user's locations; deleting an inbound or node keeps the users; a WARP account per node,
  tested by the node itself; `install.sh --remove-node`.
- Still open: WARP has not run against real Cloudflare from this code (the port fallback was tested against a dead
  endpoint only); no real second server; a location moved away loses at most the last few seconds of its node's
  traffic; node WARP keys are not in the backup.

## Done in 2.13: flags and SNI lists

- A country per inbound (the flag in the customer's app); Google in the suggested sites; Iranian sites as a separate,
  marked list.
- Still open: flags not seen in a real v2rayNG; which of the suggested names actually work from inside Iran is only
  known after a real test there. Iranian SNI only makes sense with a relay server inside Iran, which is not built.

## Done in 2.14: device limit that really cuts, guides and themes

- The limit wins over WARP, closes open connections, counts a customer once per server and says when it cannot
  work. Hiddify guides, inbound picked by name, eight themes.
- Still open: **each server counts on its own**, so a limit of 1 allows one device per server. A shared count needs
  the panel to collect addresses from every node all the time and hand the decision back. Not tested with real
  phones; the Hiddify steps come from its own documentation and were not tried in the app.

## Done in 2.15: Google in the suggested sites

- More Google names, every working target listed, no Iranian site suggested.
- Still open: none of the new names was probed from the AWS server or from inside Iran. Reality forwards unknown
  connections to the target, so a large shared front end (Google, a CDN) can be reached through the server by
  anyone; Xray has a fallback speed limit (`limitFallbackUpload`/`Download`) that the panel does not set.

## Done in 2.16: pinned Xray and a second subscription port

- The installer pins Xray 26.12.22; blocked traffic uses the firewall form there and `blackhole` on older cores.
  A second subscription port; panel ports that are already in use are refused; microsoft and apple no longer suggested.
- Still open: WebSocket, gRPC, VMess and Trojan are announced deprecated by Xray 26.12.22 (they work there). Before
  raising the pin, check that they still exist. Moving such inbounds to XHTTP or Reality is not built. Not tried with
  a real v2rayNG or Hiddify against 26.12.22.

## Done in 2.17: the users page, and a frozen SNI page

The panel froze on the SNI test page (a list sent as `null`), and one failing page could stop all redrawing. The Online page became Users with two tabs, filters, sorting and one row of buttons per user. The on/off switch no longer writes the whole user back.

## Done in 2.17.1: the Free port button

- It no longer offers to move a running inbound off its own port, and a port change is warned about in the edit form.

## Done in 2.18: new UUID and keys, ad blocker on nodes

- New UUID per user and new Reality keys per inbound, for leaked configs.
- The ad blocker reaches nodes; the Iran block names well-known Iranian sites outside `.ir`.
- Unsaved changes are shown in Settings.
- Not planned for now: a tunnel into Iran and a reverse VPN.

## Done in 2.19: identity, reports, and what the subscription says

- No customer name, address or Telegram number in logs, config names, the public page or on nodes.
- Buyers' accounts named after their Telegram username; alerts and a periodic report to the managers; a Subscription tab.
- Still open: Happ, Hiddify and INCY show the title, message and links according to their own documentation; not seen in a real app. The WARP alert covers this server's WARP, not a node's. "Heavy use" counts from the panel's start on the first day. Happ's encrypted links are not built: the local method is marked deprecated by Happ, and the current one sends the customer's secret link to Happ's server.

## Planned for 2.20

1. **Support in a private group with Topics:** one topic per customer, staff answer there with text, photo or voice, closing the topic closes the ticket.
2. **Education posts** in the bot (2.11.0 has fixed installation guides only, not posts with news or pictures).
3. **Broadcast** (owner only): all, active, expired or never bought; test send to self; password again. The bot does not yet remember people who only pressed Start, so that has to be stored first.

## Next for nodes (in this order)

1. **Run it on a real second server** and look at the node's last error, restarts and traffic for a week
   before building more on it. Everything so far ran on loopback.
2. ~~Plans with locations and quota across nodes~~ — built in 2.4.0 (all locations in a plan; a customer choosing one location is not built).
3. ~~Online page and device limit for node clients~~ — built in 2.7.0 (the limit is per email, so a customer with accounts on two servers has a separate limit on each; no shared limit across servers).
4. **Operations:** ~~version check between panel and agent, update agents from the panel~~ — built in 2.5.0. ~~Drain, update Xray on nodes, a Telegram alert when a node goes down~~ — built in 2.9.0.

## Still open from the 1.5 plan

- **Persist the stats reference.** The reference reading for traffic counters lives in memory. If the panel
  dies while Xray survives (not the normal case: systemd stops both), the bytes in between are not billed.
  Storing the last absolute reading with the usage update, in one transaction, makes it exact. Not built:
  there is no evidence of drift yet. Start when "usage in the panel" and the provider's traffic bill disagree
  by more than a few percent over a month.
- **Real-server checklist.** `azad update`, WARP test, device limit 2 with 3 IPs, online page, admin test,
  Telegram mini app inside the real app, rotate a link, `azad restore --check` on a real backup, the first
  start of 2.1.0 on the production database (it rebuilds the `inbounds` table), a node on a second server
  (install, online state, a client's traffic, a new client within a second), a test link opened from a real phone in
  Iran on mobile data and on home Wi-Fi (is the operator right, does the Telegram message arrive, does the page load
  from the subscription port). A real Happ with the routing profile (does an Iranian site open directly, are ads blocked, does `LastUpdated` make it re-apply, do the geo files download from Iran). Everything above was tested
  against a real Xray in a sandbox, none of it on the production server.

## Later, each with its trigger

| Item | Problem it solves | Start when |
|---|---|---|
| Connection reports from customers | The panel cannot see what a customer in Iran sees | Now (routing is built). A bot command or mini-app button that sends a short report (ISP, app, result). This is the only honest source of "works from Iran" data |
| Probe agent | Same, automatically | A second machine inside Iran exists (a VPS or a volunteer). Without it a health state would be a guess presented as a fact. Do not build it before then |
| sing-box core | Protocols Xray lacks (Hysteria2, TUIC) | A concrete customer need for such a protocol. A `Core` interface is extracted from the code then |
| Split `app.js` / `web.go` | Size | Do it file by file when a change touches the file, not as a project |
| Canary and rollback of core versions | A bad Xray release | There is more than one server. On one server the existing `azad update` plus the previous binary kept as `xray.old` covers it |

## Team accounts: known limits

- Team members cannot see or approve purchases at all (2.1.0), so a fake receipt can only be approved by
  the owner. The cost is speed: every purchase waits for the owner.
- Reading the log is not a control by itself; someone has to look at it.
- The mini app stays owner-only. Staff use the panel only; Telegram receipts do not reach them.
- The SNI test measures reachability of a site from the tester's browser. Success there is not proof that a
  Reality connection through this server works; the last check is a real client.

## Not planned

- Decoupling from x-ui: nothing in the code depends on it. An *importer* from an x-ui database is a separate,
  optional tool.
- Multi-tenant resellers, Postgres, Redis: a single SQLite file is enough for one server, and a backup is a file copy.
