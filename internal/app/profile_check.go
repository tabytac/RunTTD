package app

import (
	"os"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// inviteCodeIssue reports a pinned release from before invite codes, or "". A nightly
// or a custom build has no release number to judge by.
func inviteCodeIssue(client, version string) string {
	if _, _, _, ok := parseReleaseVersion(version); !ok {
		return ""
	}
	switch {
	case client == "vanilla" && compareVersions(version, "12.0-beta1") < 0:
		return messages.Text("setup.invite_code_needs_vanilla")
	case client == "jgrpp" && compareVersions(version, "0.44") < 0:
		return messages.Text("setup.invite_code_needs_jgrpp")
	}
	return ""
}

// ProfileSetupIssue reports why launching p would miss its configured intent, or ""
// when it wouldn't. It resolves paths as StartOpenTTD does and blocks on disk I/O,
// possibly on a slow network share, so callers must run it off the UI thread.
func ProfileSetupIssue(p domain.Profile, docsBasePath string) string {
	switch p.LaunchMode {
	case "file", "folder":
		if strings.TrimSpace(p.SavePath) == "" {
			if p.LaunchMode == "folder" {
				return messages.Text("setup.no_save_folder_set")
			}
			return messages.Text("setup.no_save_file_set")
		}
		gamePath := platform.ResolveProfileSavePath(docsBasePath, p.SavePath)
		if info, err := os.Stat(gamePath); err != nil {
			return messages.Text("setup.save_path_not_found")
		} else if info.IsDir() && platform.FindLatestSaveFile(gamePath, p.AutoLatestFilter, p.SaveSearchSubfolders) == "" {
			return messages.Text("setup.no_matching_saves_in_the_save")
		}
	case "multiplayer":
		server := strings.TrimSpace(p.ServerIpPort)
		if server == "" {
			return messages.Text("setup.no_server_address_set")
		}
		if strings.HasPrefix(server, "+") {
			if issue := inviteCodeIssue(p.Client, strings.TrimSpace(p.Version)); issue != "" {
				return issue
			}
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
