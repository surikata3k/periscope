<p align="center">
  <img src="docs/assets/icon-256.png" width="96" alt="Periscope icon">
</p>

<h1 align="center">Periscope</h1>

<p align="center">
  A network toolkit for Windows that lives in your system tray.<br>
  <a href="https://surikata3k.github.io/periscope/">Website</a> ·
  <a href="https://github.com/surikata3k/periscope/releases/latest/download/Periscope-Setup.exe">Download</a> ·
  <a href="https://github.com/surikata3k/periscope/releases">Releases</a>
</p>

<p align="center">
  <a href="https://github.com/surikata3k/periscope/actions/workflows/ci.yml"><img src="https://github.com/surikata3k/periscope/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/surikata3k/periscope/releases/latest"><img src="https://img.shields.io/github/v/release/surikata3k/periscope" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue" alt="GPL-3.0"></a>
</p>

---

## Tools

| | |
|---|---|
| **Overview** | Local and public IP, gateway, DNS servers and every network adapter |
| **Ping** | Live latency graph with average, jitter and packet loss (no admin rights needed) |
| **Traceroute** | Every hop to a host, with reverse DNS names |
| **DNS lookup** | A, AAAA, CNAME, MX, TXT, NS, SOA, PTR, SRV, CAA against the system DNS or public resolvers |
| **Port check** | TCP connect check on a list or range of ports, with presets |
| **Connections** | Listening ports and active connections with the owning program, like `netstat -abno` |
| **Wi-Fi** | Current connection (signal, RSSI, channel, band, standard, link speed, security) and nearby networks |

## How it behaves

- Closing or minimising the window hides it to the tray, next to the clock. Click the tray icon to bring it back; right-click for quick actions. **Quit Periscope** in the tray menu exits.
- It starts with Windows (minimised to the tray). Turn this off in Settings or the tray menu.
- Only one copy runs. Opening it again brings up the existing window.
- Every 6 hours it checks GitHub Releases for a new version. If there is one, you get a notification, a tray badge and a banner. Nothing is downloaded or installed until you click **Install**.

## Install

Download [`Periscope-Setup.exe`](https://github.com/surikata3k/periscope/releases/latest/download/Periscope-Setup.exe) and run it. It installs for the current user in `%LOCALAPPDATA%\Programs\Periscope`, with no administrator prompt.

Periscope isn't code-signed yet, so SmartScreen may warn you: choose **More info → Run anyway**.

Requirements: Windows 10 or 11, 64-bit. The installer adds Microsoft WebView2 if it's missing.

## Privacy

Periscope has no telemetry and no account. On its own it contacts only:

- `api.ipify.org` and `api6.ipify.org`, to show your public IP on the Overview page
- `api.github.com`, to check for updates (can be turned off in Settings)

All other traffic goes only to the hosts you type into a tool.

## Build from source

You need [Go](https://go.dev/dl/) 1.26+, [Node.js](https://nodejs.org/) 22+ and the Wails 3 CLI:

```powershell
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

Then:

```powershell
wails3 dev                     # run with hot reload
wails3 task build              # build bin\periscope.exe
wails3 task package            # build the installer bin\Periscope-Setup.exe (needs NSIS: winget install NSIS.NSIS)
go test ./...                  # run the tests
```

Development builds report version `dev`: they don't check for updates or turn on autostart.

### Project layout

```
main.go             app setup: window, tray, single instance, hide-to-tray
netinfo.go          adapters, gateway, DNS servers, public IP
icmp_windows.go     ICMP echo through iphlpapi (no admin rights needed)
ping.go             ping and traceroute sessions, streamed as events
dns.go              DNS queries (miekg/dns)
ports.go            TCP port check
connections.go      TCP/UDP tables with owning process
wifi.go             Wi-Fi through the native WLAN API
settings.go         settings file and Start with Windows
updates.go          background update check and notification
frontend/           Svelte 5 + TypeScript UI
build/              icons, Windows resources, NSIS installer
docs/               website (GitHub Pages)
scripts/            version stamping and icon rendering
```

## Releasing

1. Update `CHANGELOG.md`.
2. Tag and push:

   ```powershell
   git tag v1.2.3
   git push origin v1.2.3
   ```

The [release workflow](.github/workflows/release.yml) stamps the version, builds the app and installer, and publishes a GitHub release with:

- `Periscope-Setup.exe`: the installer (the website always links to the latest one)
- `periscope-windows-amd64.exe`: the plain executable the in-app updater downloads
- `SHA256SUMS`: checked by the updater before it installs anything

Tags with a suffix, such as `v1.3.0-beta.1`, are published as pre-releases, and installed copies don't update to them.

## License

Copyright © 2026 surikata3k. Periscope is free software, licensed under the [GNU General Public License v3.0](LICENSE).
