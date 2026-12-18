package main

import "consen-scribble/internal/settings"

// GetTerminalSettings reads the Console shell settings without touching the file.
func (a *App) GetTerminalSettings() (settings.TerminalPrefs, error) {
	f, err := a.settings.Peek()
	if err != nil {
		return settings.TerminalPrefs{}, err
	}
	return f.Terminal, nil
}

// SaveTerminalSettings validates and stores the Console shell settings.
func (a *App) SaveTerminalSettings(t settings.TerminalPrefs) error {
	return a.settings.SaveTerminal(t)
}

// GetUpdateSettings reads the update settings without touching the file.
func (a *App) GetUpdateSettings() (settings.UpdatePrefs, error) {
	f, err := a.settings.Peek()
	if err != nil {
		return settings.UpdatePrefs{}, err
	}
	return f.Updates, nil
}

// SetUpdateMode changes only the update mode (ask, on or off).
func (a *App) SetUpdateMode(mode string) error {
	return a.settings.SaveUpdates(func(u *settings.UpdatePrefs) error {
		u.Mode = mode
		return nil
	})
}

// SkipUpdateVersion remembers the version the user chose to skip; "" clears it.
func (a *App) SkipUpdateVersion(v string) error {
	return a.settings.SaveUpdates(func(u *settings.UpdatePrefs) error {
		u.Skipped = v
		return nil
	})
}
