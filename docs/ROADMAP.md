# AZAD roadmap

Written against the code as of 1.4.5 (one server, SQLite, Xray, Telegram bot). Each item says what problem it
solves, what it costs, and what has to be true before it is worth starting. Anything marked *unverified* is a
guess that needs a real measurement first.

## Done in 1.4.5

- Traffic counters are no longer read with `statsquery -reset`. A failed read, or a crash between read and
  database write of the sampler, used to lose that traffic. Now the absolute counters are read, the previous
  reading is kept, and a counter that went down means "the core restarted". The core's last counters are read
  once more just before it is stopped, so a restart does not lose the traffic since the last sample.
- Client IP behind a proxy: `trusted_proxies` setting. Headers are believed only from those peers; without the
  setting nothing changes.

## Next phase (1.5): make what exists trustworthy

Nothing here adds a feature a customer sees. It removes the ways the panel can silently disagree with Xray.

1. **Dirty flag for live changes (a small outbox).** `AddUser` / `RemoveUser` change the running core without a
   restart; the database is the source of truth. If the panel dies between the two, the core and the database
   differ until the next restart. Write `xray_dirty=1` before a live call and clear it after it succeeds; at
   start-up and on a timer, a set flag means "restart the core from the database". Cost: about a day. Needs:
   nothing.
2. **Persist the stats reference.** Today the reference reading lives in memory and the sampler's pending bytes
   are written every few seconds. After a panel crash the core keeps counting while no one reads it; the
   bytes are picked up by the next reading only if the core is the same process. Storing the last absolute
   reading with the usage update (same transaction) makes this exact. Cost: a day. Worth it only if the
   real-server checklist shows drift between "usage in panel" and "usage on the provider bill".
3. **Revocable subscription links.** A "rotate link" button that issues a new `sub_id` and invalidates the old
   one, with the Telegram bot sending the new link. Cost: half a day. Needs: a customer whose link leaked.
4. **Backup you can restore.** The backup is created and sent; nothing proves it restores. A `azad restore
   --check FILE` that opens the file read-only, runs `PRAGMA integrity_check` and counts rows. Cost: half a day.
5. **Real-server checklist.** `azad update`, WARP test, device limit 2 with 3 IPs, online page, admin test,
   Telegram mini app inside the real app. This comes first: items 1–4 are guesses about failure modes until
   these have been run once on the real server.

## Later, each with its trigger

| Item | Problem it solves | Start when |
|---|---|---|
| Client routing profile in the subscription (Iran direct, ads blocked) | Customers do not set routing in the app; Iranian traffic goes through the proxy | You pick the client apps to support. Profile formats differ per app, so this needs a test with each app. *unverified* which apps honour a routing block delivered through a subscription |
| Connection reports from customers | The panel cannot see what a customer in Iran sees | After the routing item. A bot command or mini-app button that sends a short report (ISP, app, result). This is the only honest source of "works from Iran" data |
| Probe agent | Same, automatically | A second machine inside Iran exists (a VPS or a volunteer). Without it a health state would be a guess presented as a fact. Do not build it before then |
| Second server | One server is one point of failure and one IP to block | Users or traffic outgrow one server, or the IP is blocked. Needs: a node API (add/remove user, read counters, restart), a node table, and subscription links that list all nodes. The core abstraction is written then, from two real examples, not before |
| sing-box core | Protocols Xray lacks (Hysteria2, TUIC) | A concrete customer need for such a protocol. A `Core` interface is extracted from the code then |
| Split `app.js` / `web.go` | Size | Do it file by file when a change touches the file, not as a project |
| Canary and rollback of core versions | A bad Xray release | There is more than one server. On one server the existing `azad update` plus the previous binary kept as `xray.old` covers it |

## Not planned

- Decoupling from x-ui: nothing in the code depends on it. An *importer* from an x-ui database is a separate,
  optional tool.
- Multi-tenant resellers, Postgres, Redis: a single SQLite file is enough for one server, and a backup is a file copy.
