package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// Settings are the user's preferences, stored in %APPDATA%\Periscope\settings.json.
type Settings struct {
	CheckUpdates bool `json:"checkUpdates"`
	FirstRunDone bool `json:"firstRunDone"`
}

// SettingsView is what the settings page shows.
type SettingsView struct {
	StartWithWindows bool   `json:"startWithWindows"`
	CheckUpdates     bool   `json:"checkUpdates"`
	Version          string `json:"version"`
	Homepage         string `json:"homepage"`
	Repository       string `json:"repository"`
	ConfigPath       string `json:"configPath"`
}

// SettingsService loads, saves and applies the user's preferences.
type SettingsService struct {
	mu   sync.Mutex
	path string
	s    Settings

	onAutostartChange func(bool)
}

func NewSettingsService() *SettingsService {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	svc := &SettingsService{
		path: filepath.Join(dir, appName, "settings.json"),
		s:    Settings{CheckUpdates: true},
	}
	if b, err := os.ReadFile(svc.path); err == nil {
		_ = json.Unmarshal(b, &svc.s)
	}
	return svc
}

// Get returns the current settings.
func (s *SettingsService) Get() SettingsView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return SettingsView{
		StartWithWindows: s.autostartEnabled(),
		CheckUpdates:     s.s.CheckUpdates,
		Version:          version,
		Homepage:         homepage,
		Repository:       "https://github.com/" + repository,
		ConfigPath:       s.path,
	}
}

// SetStartWithWindows turns launching at sign-in on or off.
func (s *SettingsService) SetStartWithWindows(on bool) error {
	app := application.Get()
	if app == nil {
		return errors.New("application not running")
	}
	var err error
	if on {
		err = app.Autostart.EnableWithOptions(application.AutostartOptions{
			Identifier: appName,
			Arguments:  []string{minimizedFlag},
		})
	} else {
		err = app.Autostart.Disable()
	}
	if s.onAutostartChange != nil {
		s.onAutostartChange(s.autostartEnabled())
	}
	return err
}

// SetCheckUpdates turns the automatic update check on or off.
func (s *SettingsService) SetCheckUpdates(on bool) error {
	s.mu.Lock()
	s.s.CheckUpdates = on
	s.mu.Unlock()
	return s.save()
}

// OpenURL opens a link in the default browser.
func (s *SettingsService) OpenURL(url string) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("only https links can be opened")
	}
	return openURL(url)
}

func (s *SettingsService) checkUpdatesEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.s.CheckUpdates
}

func (s *SettingsService) autostartEnabled() bool {
	app := application.Get()
	if app == nil {
		return false
	}
	on, err := app.Autostart.IsEnabled()
	return err == nil && on
}

// applyFirstRun turns on "Start with Windows" the first time Periscope runs.
func (s *SettingsService) applyFirstRun(app *application.App) {
	s.mu.Lock()
	done := s.s.FirstRunDone
	s.s.FirstRunDone = true
	s.mu.Unlock()
	if done || version == "dev" {
		return
	}
	_ = s.SetStartWithWindows(true)
	_ = s.save()
}

func (s *SettingsService) save() error {
	s.mu.Lock()
	b, err := json.MarshalIndent(s.s, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o644)
}

// openURL hands a URL or ms-settings: link to the Windows shell.
func openURL(url string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}
