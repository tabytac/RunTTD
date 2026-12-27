package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"runttd/internal/messages"
)

// Official endpoints. A config may override them with a custom mirror, but only
// with an https URL; see sanitizeURLs.
const (
	DefaultJgrppApiUrl   = "https://api.github.com/repos/JGRennison/OpenTTD-patches"
	DefaultVanillaMirror = "https://cdn.openttd.org/openttd-releases/"
	DefaultNightlyMirror = "https://cdn.openttd.org/openttd-nightlies/"
)

// Window size bounds. A saved size below the minimum, such as 0 or a value
// captured during teardown, falls back to the default on the next launch.
const (
	DefaultWindowWidth  = 940
	DefaultWindowHeight = 760
	minWindowWidth      = 640
	minWindowHeight     = 480
)

type Config struct {
	FirstRun           bool   `json:"-"`
	ParentDir          string `json:"parentDir"`
	DocsBasePath       string `json:"docsBasePath"`
	JgrppApiUrl        string `json:"jgrppApiUrl"`
	OSType             string `json:"osType"`
	AutoOpenLog        bool   `json:"autoOpenLog"`
	AutoCloseOnStart   bool   `json:"autoCloseOnStart"`
	Verbose            bool   `json:"verbose"`
	LogToFile          bool   `json:"logToFile"`
	SubfolderPerClient bool   `json:"subfolderPerClient"`
	ThemeVariant       string `json:"themeVariant"`
	AccentPreset       int    `json:"accentPreset"`
	DefaultClient      string `json:"defaultClient"`
	VanillaMirror      string `json:"vanillaMirror"`
	NightlyMirror      string `json:"nightlyMirror"`
	AutoLaunchProfile  string `json:"autoLaunchProfile"`
	LastProfile        string `json:"lastProfile,omitempty"`
	WindowWidth        int    `json:"windowWidth"`
	WindowHeight       int    `json:"windowHeight"`

	Profiles []Profile `json:"profiles"`
}

// NewDefaultConfig builds a FirstRun config from platform-specific paths.
// cmd/runttd resolves those paths so domain stays platform-free. OSType stays
// blank, meaning auto-detect on each machine, so a shared config works anywhere.
func NewDefaultConfig(parentDir, docsBasePath string) *Config {
	return &Config{
		FirstRun:           true,
		ParentDir:          parentDir,
		DocsBasePath:       docsBasePath,
		JgrppApiUrl:        DefaultJgrppApiUrl,
		SubfolderPerClient: true,
		VanillaMirror:      DefaultVanillaMirror,
		NightlyMirror:      DefaultNightlyMirror,
		Profiles:           []Profile{{Name: messages.English("profile.default_name"), Version: "latest"}},
	}
}

// WindowSize returns the saved main-window size, or the default when the saved
// size is below the minimum.
func (c *Config) WindowSize() (w, h float32) {
	if c.WindowWidth < minWindowWidth || c.WindowHeight < minWindowHeight {
		return DefaultWindowWidth, DefaultWindowHeight
	}
	return float32(c.WindowWidth), float32(c.WindowHeight)
}

// ConfigParseError marks a config file that exists but isn't valid JSON, so the
// caller can back it up and reset rather than fail. A read error is not a
// ConfigParseError; it wraps the os error, such as os.ErrNotExist.
type ConfigParseError struct{ err error }

func (e *ConfigParseError) Error() string {
	return messages.Text("config.parse_failed", messages.Values{"Cause": e.err})
}
func (e *ConfigParseError) Unwrap() error { return e.err }

// LoadConfig reads a config file. Invalid JSON returns a *ConfigParseError, and a
// config missing either folder comes back as FirstRun so setup fills them in.
func LoadConfig(filename string) (*Config, error) {
	data, err := readConfig(filename)
	if err != nil {
		return nil, messages.Wrap("config.read_failed", err, nil)
	}

	// Windows PowerShell 5.1 and some editors save UTF-8 with a byte order mark.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

	var config *Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, &ConfigParseError{err: err}
	}

	if config == nil {
		return nil, &ConfigParseError{err: errors.New(messages.Text("config.expected_object"))}
	}
	if len(config.Profiles) == 0 {
		config.Profiles = []Profile{{Name: messages.English("profile.default_name"), Version: "latest"}}
	}
	// A hand-written config may leave the folders out, and downloads would then land
	// relative to the working folder. Setup asks for them instead.
	config.FirstRun = strings.TrimSpace(config.ParentDir) == "" || strings.TrimSpace(config.DocsBasePath) == ""

	config.sanitizeURLs()
	return config, nil
}

// sanitizeURLs resets each mirror and API endpoint to its official default
// unless it holds a valid https URL, so a shared config can't downgrade
// downloads to http.
func (c *Config) sanitizeURLs() {
	c.JgrppApiUrl = httpsOrDefault(c.JgrppApiUrl, DefaultJgrppApiUrl)
	c.VanillaMirror = httpsOrDefault(c.VanillaMirror, DefaultVanillaMirror)
	c.NightlyMirror = httpsOrDefault(c.NightlyMirror, DefaultNightlyMirror)
}

// IsValidHTTPSURL reports whether s, ignoring surrounding whitespace, has an https
// scheme and a host. The settings UI and httpsOrDefault share it so both apply
// the same check.
func IsValidHTTPSURL(s string) bool {
	u, err := url.Parse(strings.TrimSpace(s))
	return err == nil && strings.EqualFold(u.Scheme, "https") && u.Host != ""
}

func httpsOrDefault(raw, fallback string) string {
	if IsValidHTTPSURL(raw) {
		return strings.TrimSpace(raw)
	}
	return fallback
}

// SaveConfig writes the config atomically: a synced temp file in the same folder,
// renamed over the original. A failed save leaves the original and no temp file.
func SaveConfig(filename string, config *Config) error {
	config.sanitizeURLs()
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return messages.Wrap("config.marshal_failed", err, nil)
	}

	tmpFile, err := writeTempConfig(filename, data)
	if err != nil {
		return messages.Wrap("config.write_failed", err, nil)
	}

	if err := renameConfig(tmpFile, filename); err != nil {
		os.Remove(tmpFile)
		return messages.Wrap("config.rename_failed", err, nil)
	}

	return nil
}

// writeTempConfig writes data to a new temp file next to filename and returns its
// path. A unique name keeps two instances saving at once from sharing one temp
// file, and CreateTemp's 0600 mode keeps the stored passwords private.
func writeTempConfig(filename string, data []byte) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(filename), filepath.Base(filename)+".*.tmp")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
