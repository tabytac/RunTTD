package app

import (
	"os"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/messages"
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
				return messages.Text("setup.save_path_not_found")
			} else if info.IsDir() && platform.FindLatestSaveFile(gamePath, p.AutoLatestFilter, p.SaveSearchSubfolders) == "" {
				return messages.Text("setup.no_matching_saves_in_the_save")
			}
		}
	case "multiplayer":
		if strings.TrimSpace(p.ServerIpPort) == "" {
			return messages.Text("setup.no_server_address_set")
		}
	}
	if cfg := platform.ResolveProfileConfigOverride(docsBasePath, p.ConfigFilePath); cfg != "" {
		if info, err := os.Stat(cfg); err != nil {
			return messages.Text("setup.config_file_override_not_found")
		} else if info.IsDir() {
			return messages.Text("setup.config_file_override_is_a_folder")
		}
	}
	return ""
}
