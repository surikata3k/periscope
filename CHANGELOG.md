# Changelog

All notable changes to Periscope are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Fixed

- The previous version's executable (`periscope.exe.old.*`) is deleted on the next start after an update instead of staying in the install folder.

## [0.1.1] - 2026-12-22

### Fixed

- Release workflow: publishing no longer fails on regular (non pre-release) tags.

### Changed

- Website moved to https://surikata3k.com/periscope/.

## [0.1.0] - 2026-12-22

First release.

### Added

- Overview: hostname, local and public IP, gateway, DNS servers and all network adapters.
- Ping with a live latency graph, loss and jitter.
- Traceroute with reverse DNS names.
- DNS lookup for 10 record types against the system DNS or public resolvers.
- TCP port check with presets.
- Connections: listening ports and active connections with the owning program.
- Wi-Fi: current connection details and nearby networks.
- Hides to the system tray when closed or minimised; tray menu with quick actions.
- Starts with Windows (can be turned off).
- Single instance: opening Periscope again shows the running window.
- Update check against GitHub Releases, with a notification. Installs only after you agree.
- Per-user installer (no administrator prompt).

[0.1.1]: https://github.com/surikata3k/periscope/releases/tag/v0.1.1
[0.1.0]: https://github.com/surikata3k/periscope/releases/tag/v0.1.0
