# AZAD roadmap

Written against the code as of 2.0.0 (one server, SQLite, Xray, Telegram bot, team accounts). Each item says what problem it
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

- Staff accounts with four rights (approve purchases, SNI test, view status, manage clients), an activity log,
  and a Telegram message to the owners whenever a team member approves or rejects a purchase.
- The SNI test: team members test sites from their own network in Iran, the owner compares the results and puts
  the best into a Reality inbound.
- Design for the multi-node phase: `docs/MULTINODE.md`.

## Still open from the 1.5 plan

- **Persist the stats reference.** The reference reading for traffic counters lives in memory. If the panel
  dies while Xray survives (not the normal case: systemd stops both), the bytes in between are not billed.
  Storing the last absolute reading with the usage update, in one transaction, makes it exact. Not built:
  there is no evidence of drift yet. Start when "usage in the panel" and the provider's traffic bill disagree
  by more than a few percent over a month.
- **Real-server checklist.** `azad update`, WARP test, device limit 2 with 3 IPs, online page, admin test,
  Telegram mini app inside the real app, rotate a link, `azad restore --check` on a real backup. Everything
  above was tested against a real Xray in a sandbox, none of it on the production server.

## Later, each with its trigger

| Item | Problem it solves | Start when |
|---|---|---|
| Client routing profile in the subscription (Iran direct, ads blocked) | Customers do not set routing in the app; Iranian traffic goes through the proxy | You pick the client apps to support. Profile formats differ per app, so this needs a test with each app. *unverified* which apps honour a routing block delivered through a subscription |
| Connection reports from customers | The panel cannot see what a customer in Iran sees | After the routing item. A bot command or mini-app button that sends a short report (ISP, app, result). This is the only honest source of "works from Iran" data |
| Probe agent | Same, automatically | A second machine inside Iran exists (a VPS or a volunteer). Without it a health state would be a guess presented as a fact. Do not build it before then |
| Second server (multi-node) | One server is one point of failure and one IP to block | Planned as the next phase: the design, the order of work and the costs are in `docs/MULTINODE.md`. Step 1 (a node table and the local core behind one interface, no new behaviour) can start now |
| sing-box core | Protocols Xray lacks (Hysteria2, TUIC) | A concrete customer need for such a protocol. A `Core` interface is extracted from the code then |
| Split `app.js` / `web.go` | Size | Do it file by file when a change touches the file, not as a project |
| Canary and rollback of core versions | A bad Xray release | There is more than one server. On one server the existing `azad update` plus the previous binary kept as `xray.old` covers it |

## Team accounts: known limits

- A member with "approve purchases" can approve a fake receipt. The log and the Telegram message make it
  visible, they do not prevent it. If money matters more than speed, keep approval with the owner.
- Reading the log is not a control by itself; someone has to look at it.
- The mini app stays owner-only. Staff use the panel (and the Telegram receipt buttons).
- The SNI test measures reachability of a site from the tester's browser. Success there is not proof that a
  Reality connection through this server works; the last check is a real client.

## Not planned

- Decoupling from x-ui: nothing in the code depends on it. An *importer* from an x-ui database is a separate,
  optional tool.
- Multi-tenant resellers, Postgres, Redis: a single SQLite file is enough for one server, and a backup is a file copy.
