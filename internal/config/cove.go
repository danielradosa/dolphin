package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type Cove struct {
	Config string
	Cache  string
	Data   string
}

func OpenCove() (Cove, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Cove{}, err
	}

	var c Cove
	if runtime.GOOS == "windows" {
		cfgBase, err := os.UserConfigDir() // %appdata%
		if err != nil {
			cfgBase = home
		}
		cacheBase, err := os.UserCacheDir() // %localappdata%
		if err != nil {
			cacheBase = cfgBase
		}
		c.Config = xdgOr("XDG_CONFIG_HOME", filepath.Join(cfgBase, "dolphin"))
		c.Cache = xdgOr("XDG_CACHE_HOME", filepath.Join(cacheBase, "dolphin", "cache"))
		c.Data = xdgOr("XDG_DATA_HOME", filepath.Join(cacheBase, "dolphin", "data"))
	} else {
		// mac & linux
		c.Config = xdgOr("XDG_CONFIG_HOME", filepath.Join(home, ".config", "dolphin"))
		c.Cache = xdgOr("XDG_CACHE_HOME", filepath.Join(home, ".cache", "dolphin"))
		c.Data = xdgOr("XDG_DATA_HOME", filepath.Join(home, ".local", "share", "dolphin"))
	}

	return c, nil
}

func xdgOr(envKey, fallback string) string {
	if v := os.Getenv(envKey); v != "" {
		return filepath.Join(v, "dolphin")
	}
	return fallback
}

func (c Cove) ConfigFile() string    { return filepath.Join(c.Config, "config") }
func (c Cove) BookmarksFile() string { return filepath.Join(c.Config, "bookmarks") }
func (c Cove) EngineDataDir() string { return filepath.Join(c.Data, "engine") }

func (c Cove) SessionFile() string   { return filepath.Join(c.Data, "session.json") }
func (c Cove) HistoryFile() string   { return filepath.Join(c.Data, "history") }
func (c Cove) DownloadsFile() string { return filepath.Join(c.Data, "downloads") }

func (c Cove) FiltersDir() string { return filepath.Join(c.Cache, "filters") }

type Stamp struct {
	changed time.Time
	size    int64
}

func StampOf(path string) Stamp {
	info, err := os.Stat(path)
	if err != nil {
		return Stamp{}
	}
	return Stamp{changed: info.ModTime(), size: info.Size()}
}

func (c Cove) EnsureDirs() error {
	for _, dir := range []string{c.Config, c.Cache, c.Data, c.EngineDataDir(), c.FiltersDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func Open() (Cove, Tide, error) {
	cove, err := OpenCove()
	if err != nil {
		return Cove{}, Tide{}, err
	}
	if err := cove.EnsureDirs(); err != nil {
		return Cove{}, Tide{}, err
	}

	tide, err := LoadTide(cove.ConfigFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: config error:", err)
	}
	return cove, tide, nil
}
