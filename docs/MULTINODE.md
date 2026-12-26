# Multi-node: servers and IPs in several countries

Status: **steps 1 and 2 of the order of work and the subscription part of step 3 are built in 2.1.0** (nodes,
agent, one subscription across nodes, per-node traffic). **Step 4 (plans with locations, quota summed across nodes) is built in 2.4.0.** Of the operations step, node health, the version check and updating the agent from the panel are built in 2.5.0; drain, updating Xray and a node-down alert are built in 2.9.0. The sections below keep the original design; the first section says
where the built version differs from it and what is missing.

## What 2.1.0 does

- A **node** is another machine that runs `azad node` (installer: `install.sh --node-panel URL --node-token T`, the same script and binary as the panel; the command in the panel adds `--version` with the panel's own release since 2.4.1).
  The owner adds it in the panel (Nodes page), gets a command with a one-time token, and runs it on the other
  server. Nothing of the panel (bot, customers database, login) is installed there.
- An **inbound** has a server: this one (node 0) or a node. It is chosen when the inbound is made and cannot be
  changed later (make a new inbound on the other server). The same port may be used on two servers; on one
  server it may not (`UNIQUE(node_id, port)`, the old table-wide `UNIQUE(port)` is removed by a table rebuild
  the first time 2.1.0 starts).
- The agent dials the panel (design choice 2): `GET /node/v1/sync` is a long poll, `POST /node/v1/report` every
  10 seconds. Both live on the panel's own port under its random base path, with a per-node bearer token
  (stored as a SHA-256 hash, shown once) and no session or CSRF header. Wrong tokens are rate-limited per
  client address (10 in 5 minutes).
- **State is derived, not versioned.** For each request the panel builds what the node must serve from the
  database: the node's enabled inbounds and the clients that may connect now (enabled, not expired, under
  quota). A hash of that state is compared with the one the agent sends. So a new customer, a deleted one, an
  expiry, a quota that ran out and an edited inbound all reach the node by the same path, within about a
  second, without a version counter to keep in step at every place that changes data. The cost: every waiting
  request rebuilds the state once a second (cheap for tens of nodes; revisit before hundreds).
- The agent keeps a small database of its own (`agent.db`) with the last state. After a reboot it serves the
  customers at once, before the panel answers. It adds and removes clients on the running core live, and
  restarts the core only when an inbound itself changed (or a live call failed).
- **Traffic is counted once.** The agent reads the core's counters (as deltas, the same code the panel uses for
  its own core), puts them into a numbered batch and resends that batch until the panel confirms it. The panel
  stores the last batch number per node and applies a batch in one transaction: a batch it already has is
  confirmed again without being added, a batch that skips a number is refused with the panel's own number so
  the agent renumbers. Usage is credited only to clients on that node's inbounds.
- The subscription (and the direct link and QR) of a client on a node uses the node's address, and its name
  starts with the flag and the node's name (`🇩🇪 Berlin-main-alice`). A switched-off node drops out of
  subscriptions and nothing is sold on it.
- The panel's own core is built from its own inbounds only (`xray.LocalOnly`); creating, editing or deleting a
  node's inbound or client never restarts the panel's core.
- Health: last contact, core running, core version, agent version and the last error the agent hit are shown
  on the Nodes page. A node counts as online when its agent was in touch in the last 45 seconds.
- A disabled node gets an empty state: it stops serving at its next sync.

## What 2.4.0 adds: plans with locations

- A plan lists inbounds (`plans.inbound_ids`). The decision asked in "Questions for the owner" is taken as **all locations in the plan** (a plan is a bundle); letting the customer pick one location at purchase is not built.
- Approving a purchase creates one client per location, same `sub_id`, `shared=1`, same limit and expiry. `Client.Used()` returns the sum over the group; everything that asked "is it over quota" (`xray.Eligible`, node state, subscription, enforcement job) now goes through it, so the rows switch off together.
- Customer-level things (editing, reset, renewal, Telegram warnings, bot/mini-app lists) work on the group; the first row is the "lead".
- Rows made by hand (`shared=0`) are untouched. All or nothing at purchase.
- Limits: see `CHANGELOG.md` 2.4.0.

## What 2.5.0 adds: health and updates from the panel

- Health: the agent's report carries CPU, memory, disk, load, uptime, restarts of its core and whether it can replace its own binary. The panel derives one level and the reasons (`viewOf` in `internal/web/nodes.go`); thresholds are constants there.
- Update: the owner's request is a row state on the node (`update_to`, `update_id`, `update_state`); it travels to the agent in the answer to its report and is closed by the agent's next reports. The agent downloads from the release of its own installed repository (`<install dir>/repo`), never from an address the panel names; the panel only names a version number. Checks and limits: `CHANGELOG.md` 2.5.0.

## What 2.1.0 does not do (known gaps)

- **Plans with locations and quota across nodes:** built in 2.4.0 (section above); this item was a gap in 2.1.0.
- **Device limit, online page and live speed** (since 2.7.0) cover node customers. The node enforces the limit on its
  own core (the panel sends each client's limit in the state; the agent runs the same limiter and reports the
  devices it holds and the addresses it refused). The agent sends the addresses and speeds only while the panel says
  a page is watching, so an idle node does nothing extra. The limit is per account: a customer with an account on two
  servers has a separate limit on each. The panel keeps what a node said for 45 seconds and shows nobody after that.
  Agents older than 2.7.0 send nothing of this; update them from the Nodes page.
- **TLS inbounds** (WebSocket/gRPC with a certificate) are refused on nodes: a node has no certificate. Reality
  and no-security inbounds work. **Ad blocker** is not applied on nodes. **WARP** is (since 2.12.0): the panel makes one account per node and sends its profile in the state; the node tests it before routing through it.
- **Reality scan** runs from the panel's network, not from the node (the form says so).
- **IPv6** node addresses are refused (the link builder does not bracket them).
- A batch of traffic that was in the agent's memory when the agent was killed is lost (up to about 10 seconds
  of traffic). The panel and the agent can disagree on the batch number only if the panel database was
  restored from an older backup or two agents use one token; the agent renumbers in the first case, the
  second is not detected.
- Ports on a node are not checked against what else runs there. The panel only avoids its own inbounds on
  that node and 10085 (the agent's control port); a clash shows up as the node's last error.
- **Operations (step 5):** version check and agent update (2.5.0); drain, Xray update and a node-down alert (2.9.0).
- **Not tested:** a node on a real second server, real latency or packet loss, install.sh in node mode (it is
  syntax-checked and its argument checks were run, nothing more), and whether any node is reachable from Iran.
  The tests use a real Xray as the agent's core on the same machine, over loopback.

## Where it differs from the design below

| Design | Built |
|---|---|
| Enrollment token exchanged for a long-lived token | One token, shown once, replaceable ("new token" cuts the old agent off at once). Simpler; a leaked install command is a leaked node token until it is replaced |
| Version number and `PATCH` with a base version | Derived state and a hash (see above) |
| Absolute counters plus a boot id from the agent | Deltas in numbered batches, resent until confirmed |
| Pinned panel certificate when the panel has none | Not built: the agent refuses `http://` unless started with `--insecure`, and the panel page warns when the panel has no SSL |
| `GET health`, `POST restart` calls from the panel | Health arrives with every report; there is no remote restart |

## The original design (written against 2.0.0)

### What the goal is, and what it is not

Goal: one panel, several servers ("nodes") in different countries, one subscription link per customer that
lists a connection for every node the customer has paid for.

What more nodes do **not** do: they do not make a connection work from Iran. Whether a connection survives
depends on the node's IP and network (some hosting ranges are blocked more than others), on the Reality target
and on the protocol. A node in another country with a flagged IP is as useless as the first one. So the value
of a node is (a) a second IP when one is blocked and (b) spreading load. Choose the provider before the
country.

## What in the code assumes one server

These are the places a node concept touches. Each is a real function or file today.

| Today | With nodes |
|---|---|
| `xray.Manager` runs one core and `service` calls it directly | The panel talks to a *node* (the local core is node 0) through one interface |
| `Inbound` has no owner server; a `Client` belongs to an inbound | `Inbound.NodeID` (0 = this server). Clients stay on their inbound, so a customer on three nodes has three client rows with the same `SubID` |
| Subscription links are built from `server_domain` | Each link uses its node's public host and a label with the country |
| Traffic: local gRPC stats, absolute counters, delta per sample | The same per node. The agent returns absolute counters and a boot id; the panel computes the delta exactly as `takeLocked` does now |
| Device limit: local limiter and routing rules | Stays per node (a "device" is an IP seen by that node) |
| Ad blocker data, WARP, certificates, backups | Per node, see below |

The useful part: the subscription already groups clients by `SubID` (rotate-link moves all of them together).
Listing several inbounds in one subscription needs no new concept. Multi-node is mostly "the inbound lives
somewhere else".

## The node agent

The same binary in another mode (`azad node`), so there is one thing to build, sign and update. It runs one
Xray core and does only what the panel tells it.

**Declarative, not a command stream.** The panel keeps a *desired state per node*: its inbounds, their
clients, a version number. The agent applies a full state or a diff against a base version. If a call is
lost, the next one fixes it; if the base version does not match, the agent asks for the full state. This is
the same idea as the dirty flag in 1.5: after a failure the answer is "converge again", not "remember what to
undo".

Calls (all authenticated, all idempotent):

- `GET state-version`, `PUT state` (full), `PATCH state` (add or remove clients, with `base_version`)
- `GET stats`: absolute counters plus `boot_id` of the core. A lower counter or a new boot id means the core
  restarted, same rule as today
- `GET health`: core running, last restart error, clock, disk
- `POST restart`

**Who dials whom.** Two choices:

1. Panel to node: simple, low latency, but every node needs an open port and the panel needs to know its
   address.
2. Node to panel (long poll on the panel, the node asks "anything newer than version N?"): only the panel
   needs an open port; nodes work behind NAT; a new customer is on the node within about a second.

Recommendation: 2. The panel is already the one public service. The cost is a long-poll endpoint on the panel
and a per-node token.

**Enrollment.** The panel creates a node row and shows one command with a one-time enrollment token. The
agent exchanges it for a long-lived per-node token (stored hashed on the panel). Revoking a node deletes the
token. Transport is HTTPS to the panel's existing certificate or, without one, a pinned panel certificate
fingerprint inside the enrollment command. Without a certificate there is no safe channel, so a node cannot
be added to a panel that has none; that is a real prerequisite, not a detail.

**Blast radius.** A node receives only its own inbounds and clients, plus the Reality private key of those
inbounds. A stolen node exposes its customers' UUIDs and its keys, nothing from other nodes and not the panel
login.

## Subscription, plans, billing

- The subscription handler collects the links of all enabled clients with that `SubID`, from all nodes, and
  labels each (`🇩🇪 Frankfurt` and so on; the country is a field of the node).
- A plan gets a set of nodes ("locations"). Buying it creates one client per node. Renewal and quota apply to
  the whole set.
- Quota is the **sum** of the customer's usage over its client rows; the limiter in the panel checks the sum at
  each sample and disables all rows. The overshoot is bounded by the sampling interval times the speed on all
  nodes; say so in the plan text instead of promising exact cut-off.
- Expiry is simple: same date on every row.

## Things that need a decision, not just code

- **TLS inbounds** (WebSocket/gRPC behind a CDN) need a domain and certificate per node. Version one should be
  Reality-only on remote nodes; the main server keeps what it has.
- **Reality target scan.** The scan runs where the panel runs. A node must reach the target itself, and its
  network may differ. The scan has to run on the node (`POST scan` on the agent). The SNI test by your team
  (2.0) measures reachability of the site from Iran and is independent of the node, but the "TLS 1.3 and h2"
  part must come from the node that will use the target.
- **Ad blocker per node.** The ad list is a 10 MB file. Either each node downloads it itself on the panel's
  schedule, or the panel does not offer it on nodes. (WARP per node is built since 2.12.0.)
- **Health.** The panel can know that a node answers the panel. It cannot know that the node is reachable
  from Iran. Do not show "online from Iran". Hiding a node from subscriptions when it fails the panel's
  check is fine and should be a setting.
- **Backups.** The node holds no data that the panel cannot rebuild from its own database, so the node is
  disposable. That is a design goal: reinstall = enroll again.

## Order of work (each step ships alone)

1. **Node 0.** Add `nodes` table and `Inbound.NodeID` (default 0), put the local core behind a small `Node`
   interface. No new behaviour; all existing tests must pass unchanged. This is the step that proves the
   abstraction is right before anything depends on it.
2. **Agent and enrollment.** `azad node`, long poll, full-state apply, stats, health. Tested with two real
   Xray processes on one machine (loopback, different ports); this part can be tested in the sandbox.
3. **Subscription across nodes and per-node stats.** Sum usage, labels, country.
4. **Plans with locations.** Order flow creates a client per node; renewal; quota across nodes.
5. **Operations.** Drain (stop new customers on a node), remove a node (move or delete its clients), version
   check between panel and agent, update agents from the panel.

## What it costs

- Each node is another VPS bill and another machine to keep updated. A node in a hosting range that is
  already blocked adds cost and no value, so look at the provider before buying.
- About four to six weeks of careful work; step 1 and 2 are the risky ones.
- **Not testable here:** real nodes in other countries, real latency and packet loss between them and the
  panel, and whether any of them is reachable from Iran. Loopback tests prove the protocol, not the network.

## Do not build with it

A sing-box core, a generic `CoreDriver`, Postgres or Redis. None of them is needed for several Xray nodes
controlled by one SQLite-backed panel. They can be added later if a real need appears.

## Questions for the owner before step 1

1. How many nodes in the next six months (2, 5, 20)? Above about 10 the long-poll design and per-node health
   need more work.
2. Do customers get all locations in a plan or choose one? It changes the plan model.
3. Which providers? It decides whether Reality-only is acceptable and whether a node can have IPv6.
