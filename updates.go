package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	firstCheckDelay = 15 * time.Second
	checkInterval   = 6 * time.Hour
)

// UpdateInfo describes a newer release.
type UpdateInfo struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	URL     string `json:"url"`
}

// UpdateService checks GitHub Releases in the background and, when a newer
// version exists, tells the user. Nothing is downloaded until they agree.
type UpdateService struct {
	settings *SettingsService
	notifier *notifications.NotificationService

	mu        sync.Mutex
	app       *application.App
	tray      *application.SystemTray
	window    *application.WebviewWindow
	ready     bool
	available *UpdateInfo
	notified  string
}

func NewUpdateService(settings *SettingsService) *UpdateService {
	return &UpdateService{settings: settings, notifier: notifications.New()}
}

// attach wires the service to the running app. Called from main before Run.
func (u *UpdateService) attach(app *application.App, tray *application.SystemTray, window *application.WebviewWindow) {
	u.app, u.tray, u.window = app, tray, window

	if version == "dev" {
		return // development builds never update themselves
	}
	gh, err := github.New(github.Config{
		Repository:    repository,
		ChecksumAsset: "SHA256SUMS",
	})
	if err != nil {
		app.Logger.Error("updater", "error", err)
		return
	}
	if err := app.Updater.Init(updater.Config{
		CurrentVersion: version,
		Providers:      []updater.Provider{gh},
	}); err != nil {
		app.Logger.Error("updater", "error", err)
		return
	}
	u.ready = true

	u.notifier.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error == nil {
			showWindow(u.window)
			u.Install()
		}
	})
	go u.loop()
}

// ServiceStartup starts the notification service alongside the app.
func (u *UpdateService) ServiceStartup(ctx context.Context, opts application.ServiceOptions) error {
	if err := u.notifier.ServiceStartup(ctx, opts); err != nil {
		// Notifications are a nice-to-have; the tray and in-app banner still work.
		application.Get().Logger.Warn("notifications unavailable", "error", err)
	}
	return nil
}

func (u *UpdateService) ServiceShutdown() error { return u.notifier.ServiceShutdown() }

func (u *UpdateService) loop() {
	time.Sleep(firstCheckDelay)
	for {
		if u.settings.checkUpdatesEnabled() {
			u.checkQuietly()
		}
		time.Sleep(checkInterval)
	}
}

// checkQuietly looks for a new release without opening any window.
func (u *UpdateService) checkQuietly() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rel, err := u.app.Updater.Check(ctx)
	if err != nil || rel == nil {
		return
	}
	info := UpdateInfo{
		Version: strings.TrimPrefix(rel.Version, "v"),
		Notes:   rel.Notes,
		URL:     "https://github.com/" + repository + "/releases/tag/v" + strings.TrimPrefix(rel.Version, "v"),
	}

	u.mu.Lock()
	u.available = &info
	first := u.notified != info.Version
	u.notified = info.Version
	u.mu.Unlock()

	u.tray.SetIcon(trayIconUpdate)
	u.tray.SetTooltip(appName + " - update " + info.Version + " available")
	u.app.Event.Emit("update:available", info)

	if first {
		_ = u.notifier.SendNotification(notifications.NotificationOptions{
			ID:    "update-" + info.Version,
			Title: "Periscope " + info.Version + " is available",
			Body:  "Click to see what's new and install it.",
		})
	}
}

// Available returns the pending update, if any.
func (u *UpdateService) Available() *UpdateInfo {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.available
}

// CurrentVersion returns the running version.
func (u *UpdateService) CurrentVersion() string { return version }

// CheckNow opens the update window, which checks and shows the result.
func (u *UpdateService) CheckNow() error {
	if !u.ready {
		return errors.New("updates are disabled in development builds")
	}
	go func() {
		if err := u.app.Updater.CheckAndInstall(context.Background()); err != nil {
			u.app.Logger.Error("update", "error", err)
		}
	}()
	return nil
}

// Install shows the release notes and lets the user install the update.
func (u *UpdateService) Install() error { return u.CheckNow() }
