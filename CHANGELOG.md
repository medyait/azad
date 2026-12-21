# Changelog

All notable AZAD changes are documented here. This project follows Semantic Versioning (`MAJOR.MINOR.PATCH`).

## [Unreleased]

### Changed
- The panel root now serves the new UI (Preact + htm vendored in the binary: no CDN, no build step). It has a sidebar, dark/light theme, Persian (RTL) and English, toast and confirm dialogs instead of `alert`/`prompt`, and a dashboard with CPU, RAM, storage, load, network speed and online users. All URLs are relative, so it works under the random base path.
- The previous panel is still available at `legacy.html` (same login) for the pages that are not ported yet: inbounds, clients, plans, orders, WARP and settings.

### Added
- Ad blocker: a switch on the dashboard (`adblock` setting) routes `geosite:category-ads-all` domains to the blackhole outbound, so ads and trackers never use a client's traffic quota. Xray restarts when it changes.
- Inbounds page in the new UI: summary cards, inbound table with expandable client rows, enable switches, traffic and expiry, add and edit client, delete, and a QR/link dialog.

### Fixed
- Dashboard charts are drawn as smooth curves with an area fill instead of jagged polylines.

### Tests
- `TestPanelUIUnderBasePath` checks the page, its assets and the legacy page under a base path, and that nothing is served outside it.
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