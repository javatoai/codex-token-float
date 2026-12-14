package desktop

import (
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const defaultRefreshSeconds = 2

const (
	compactTextSystem = iota
	compactTextDark
	compactTextLight
)

var refreshChoices = [...]int{1, defaultRefreshSeconds, 5}

type desktopSettings struct {
	RefreshSeconds   int    `json:"refreshSeconds"`
	ShowAmount       bool   `json:"showUSD"`        // Keep the key used by earlier versions.
	ShowTokenRate    bool   `json:"showOutputRate"` // Keep the existing rate visibility setting.
	CompactTextColor int    `json:"compactTextColor,omitempty"`
	AnimateCounts    bool   `json:"animateCounts"`
	GroupByModel     bool   `json:"groupByModel"`
	ConvertCNY       bool   `json:"convertCNY"`
	ShowCNY          bool   `json:"showCNY"`
	CNYPerUSD        string `json:"cnyPerUSD,omitempty"`
}

func defaultSettings() desktopSettings {
	return desktopSettings{
		RefreshSeconds: defaultRefreshSeconds, ShowAmount: true, ShowTokenRate: true, AnimateCounts: true,
	}
}

func (s desktopSettings) interval() time.Duration {
	return time.Duration(s.RefreshSeconds) * time.Second
}

func parseExchangeRate(text string) *big.Rat {
	text = strings.TrimSpace(text)
	if strings.ContainsFunc(text, func(c rune) bool { return c != '.' && (c < '0' || c > '9') }) {
		return nil
	}
	rate, ok := new(big.Rat).SetString(text)
	if !ok || rate.Sign() <= 0 {
		return nil
	}
	return rate
}

func loadSettings(path string) desktopSettings {
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultSettings()
	}
	settings := defaultSettings()
	if err := json.Unmarshal(data, &settings); err != nil {
		return defaultSettings()
	}
	if !slices.Contains(refreshChoices[:], settings.RefreshSeconds) {
		settings.RefreshSeconds = defaultRefreshSeconds
	}
	if settings.CompactTextColor < compactTextSystem || settings.CompactTextColor > compactTextLight {
		settings.CompactTextColor = compactTextSystem
	}
	if settings.CNYPerUSD != "" || settings.ConvertCNY {
		settings.CNYPerUSD = strings.TrimSpace(settings.CNYPerUSD)
		if parseExchangeRate(settings.CNYPerUSD) == nil {
			settings.CNYPerUSD = ""
			settings.ConvertCNY = false
		}
	}
	return settings
}

func saveSettings(path string, settings desktopSettings) error {
	file, err := os.CreateTemp(filepath.Dir(path), "settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(settings)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
