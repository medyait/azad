# Multi-node: servers and IPs in several countries

Status: **design only, nothing of this is built.** Written against 2.0.0. It says what has to change in the
code, what it costs, and in which order to build it so that each step can be shipped and tested alone.

## What the goal is, and what it is not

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
- **Ad blocker and WARP per node.** The ad list is a 10 MB file. Either each node downloads it itself on the
  panel's schedule, or the panel does not offer it on nodes in the first version. WARP needs per-node setup;
  leave it off nodes in version one.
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
