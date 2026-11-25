package app

import (
	"os"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/platform"
)

// ProfileSetupIssue reports why launching p would miss its configured intent, or ""
// when it wouldn't. It resolves paths as StartOpenTTD does and blocks on disk I/O,
// possibly on a slow network share, so callers must run it off the UI thread.
func ProfileSetupIssue(p domain.Profile, docsBasePath string) string {
	switch p.LaunchMode {
	case "file", "folder":
		if p.SavePath != "" {
			gamePath := platform.ResolveProfileSavePath(docsBasePath, p.SavePath)
			if info, err := os.Stat(gamePath); err != nil {
				return "Save path not found"
			} else if info.IsDir() && platform.FindLatestSaveFile(gamePath, p.AutoLatestFilter, p.SaveSearchSubfolders) == "" {
				return "No matching saves in the save folder"
			}
		}
	case "multiplayer":
		if strings.TrimSpace(p.ServerIpPort) == "" {
			return "No server address set"
		}
	}
	if cfg := platform.ResolveProfileConfigOverride(docsBasePath, p.ConfigFilePath); cfg != "" {
		if info, err := os.Stat(cfg); err != nil {
			return "Config file override not found"
		} else if info.IsDir() {
			return "Config file override is a folder, not a file"
		}
	}
	return ""
}
