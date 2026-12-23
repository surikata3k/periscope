// Periscope - a network toolkit that lives in the Windows system tray.
// Copyright (C) 2026 surikata3k
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package main

import (
	"embed"
	"log"
	"os"
	"slices"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/tray.png
var trayIcon []byte

//go:embed build/tray-update.png
var trayIconUpdate []byte

// version is set at build time with -ldflags "-X main.version=1.2.3".
var version = "dev"

const (
	appName    = "Periscope"
	appID      = "com.surikata3k.periscope"
	repository = "surikata3k/periscope"
	homepage   = "https://surikata3k.com/periscope/"

	// minimizedFlag is passed when Windows launches the app at sign-in.
	minimizedFlag = "--minimized"
)

func init() {
	application.RegisterEvent[PingReply]("ping:reply")
	application.RegisterEvent[PingSummary]("ping:done")
	application.RegisterEvent[TraceHop]("trace:hop")
	application.RegisterEvent[TraceDone]("trace:done")
	application.RegisterEvent[UpdateInfo]("update:available")
	application.RegisterEvent[string]("nav")
}

func main() {
	var (
		window   *application.WebviewWindow
		quitting atomic.Bool
	)

	settings := NewSettingsService()
	updates := NewUpdateService(settings)

	app := application.New(application.Options{
		Name:        appName,
		Description: "Network toolkit that lives in your system tray",
		Services: []application.Service{
			application.NewService(&NetInfoService{}),
			application.NewService(NewPingService()),
			application.NewService(&DNSService{}),
			application.NewService(&PortService{}),
			application.NewService(&ConnectionsService{}),
			application.NewService(&WifiService{}),
			application.NewService(settings),
			application.NewService(updates),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				showWindow(window)
			},
		},
		Windows: application.WindowsOptions{
			// Keep running when the only window is hidden.
			DisableQuitOnLastWindowClosed: true,
		},
		ShouldQuit: func() bool {
			quitting.Store(true)
			return true
		},
	})

	startHidden := slices.Contains(os.Args[1:], minimizedFlag)

	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            appName,
		Width:            1080,
		Height:           700,
		MinWidth:         860,
		MinHeight:        560,
		Hidden:           startHidden,
		BackgroundColour: application.NewRGB(14, 17, 22),
		URL:              "/",
	})

	// Closing the window sends Periscope to the tray instead of quitting.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if quitting.Load() {
			return
		}
		window.Hide()
		e.Cancel()
	})

	// Minimising also sends it to the tray, so it doesn't sit in the taskbar.
	window.OnWindowEvent(events.Common.WindowMinimise, func(*application.WindowEvent) {
		window.Hide()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip(appName)
	tray.OnClick(func() { toggleWindow(window) })
	tray.OnDoubleClick(func() { showWindow(window) })
	tray.SetMenu(buildTrayMenu(app, window, settings, updates))

	updates.attach(app, tray, window)

	// The first run turns on "Start with Windows" by default, and every start
	// clears the executable an update left behind.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		settings.applyFirstRun(app)
		scheduleOldBinaryCleanup()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func buildTrayMenu(app *application.App, window *application.WebviewWindow, settings *SettingsService, updates *UpdateService) *application.Menu {
	menu := app.NewMenu()
	menu.Add("Open Periscope").OnClick(func(*application.Context) { showWindow(window) })
	menu.AddSeparator()

	menu.Add("Copy local IP").OnClick(func(*application.Context) {
		if ip := primaryLocalIP(); ip != "" {
			app.Clipboard.SetText(ip)
		}
	})
	menu.Add("Copy public IP").OnClick(func(*application.Context) {
		go func() {
			if ip, err := (&NetInfoService{}).GetPublicIP(); err == nil && ip.IPv4 != "" {
				app.Clipboard.SetText(ip.IPv4)
			}
		}()
	})
	menu.AddSeparator()

	for _, page := range []struct{ label, id string }{
		{"Ping…", "ping"},
		{"Traceroute…", "trace"},
		{"DNS lookup…", "dns"},
		{"Port check…", "ports"},
	} {
		menu.Add(page.label).OnClick(func(*application.Context) {
			showWindow(window)
			app.Event.Emit("nav", page.id)
		})
	}
	menu.AddSeparator()

	autostart := menu.AddCheckbox("Start with Windows", settings.autostartEnabled())
	autostart.OnClick(func(ctx *application.Context) {
		_ = settings.SetStartWithWindows(ctx.ClickedMenuItem().Checked())
	})
	settings.onAutostartChange = func(on bool) { autostart.SetChecked(on) }

	menu.Add("Check for updates…").OnClick(func(*application.Context) {
		updates.CheckNow()
	})
	menu.AddSeparator()
	menu.Add("Quit Periscope").OnClick(func(*application.Context) { app.Quit() })
	return menu
}

func showWindow(w *application.WebviewWindow) {
	if w == nil {
		return
	}
	w.Show()
	if w.IsMinimised() {
		w.UnMinimise()
	}
	w.Focus()
}

func toggleWindow(w *application.WebviewWindow) {
	if w.IsVisible() && !w.IsMinimised() {
		w.Hide()
		return
	}
	showWindow(w)
}
