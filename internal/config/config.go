// Package config resolves file locations and loads the weather API key.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DirEnv overrides the config directory (useful for tests).
	DirEnv = "PLANT_CONFIG_DIR"
	// KeyEnv overrides the API key file.
	KeyEnv = "PLANT_WEATHER_API_KEY"

	appDir      = "plant-cli"
	keyFile     = "weather_api_key"
	settingFile = "settings.json"
	plantFile   = "plants.json"
	weatherFile = "weather.json"
)

// Paths holds the locations of all files the CLI uses.
type Paths struct {
	Dir      string
	Key      string
	Settings string
	Plants   string
	Weather  string
}

// Resolve returns the file paths, honoring PLANT_CONFIG_DIR.
func Resolve() (Paths, error) {
	dir := os.Getenv(DirEnv)
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return Paths{}, fmt.Errorf("locate config dir: %w", err)
		}
		dir = filepath.Join(base, appDir)
	}
	return Paths{
		Dir:      dir,
		Key:      filepath.Join(dir, keyFile),
		Settings: filepath.Join(dir, settingFile),
		Plants:   filepath.Join(dir, plantFile),
		Weather:  filepath.Join(dir, weatherFile),
	}, nil
}

// ErrNoKey means no API key is configured.
var ErrNoKey = errors.New("no weather API key")

// LoadKey returns the data.go.kr service key from PLANT_WEATHER_API_KEY or
// the key file. The key is never printed. A URL-encoded ("Encoding") key is
// decoded so that it is not encoded twice when building the request.
func LoadKey(p Paths) (string, error) {
	key := os.Getenv(KeyEnv)
	if key == "" {
		b, err := os.ReadFile(p.Key)
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%w: create %s or set %s", ErrNoKey, p.Key, KeyEnv)
		}
		if err != nil {
			return "", fmt.Errorf("read API key file: %w", err)
		}
		key = string(b)
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", fmt.Errorf("%w: key file is empty", ErrNoKey)
	}
	if strings.Contains(key, "%") {
		if dec, err := url.QueryUnescape(key); err == nil {
			key = dec
		}
	}
	return key, nil
}
