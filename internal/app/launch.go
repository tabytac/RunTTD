package app

import (
	"context"
	"errors"
	"os"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// LaunchResult reports how a launch ended so a caller can map it to an exit code
// or a UI state; the readable detail has already gone to UpdateStatus and the log.
type LaunchResult int

const (
	LaunchStarted      LaunchResult = iota
	LaunchCancelled                 // ctx was cancelled, or the confirm gate declined
	LaunchProfileError              // the custom or install folder is unusable
	LaunchVersionError              // the version could not be resolved, downloaded, or located
	LaunchStartError                // the install is present but the game did not start
)

type LaunchPhase int

const (
	LaunchPreparing LaunchPhase = iota
	LaunchDownloading
	LaunchExtracting
	LaunchFinishing
)

func (p LaunchPhase) Cancellable() bool {
	return p == LaunchPreparing || p == LaunchDownloading
}

// LaunchDeps carries everything the launch pipeline needs from its caller, so
// the pipeline itself stays free of any UI. Observer must not be nil; every
// callback may be, and is then skipped.
type LaunchDeps struct {
	Config   *domain.Config
	Logger   *platform.Logger         // the download helper's log sink
	Observer platform.ProcessObserver // pipeline log lines plus the game's lifecycle callbacks

	UpdateStatus func(status string)
	OnProgress   platform.ProgressFunc
	OnPhase      func(LaunchPhase, string) // synchronous phase updates, with UpdateStatus as the fallback
	OnError      func()

	// InvalidateCaches is called after a download adds a new folder on disk.
	InvalidateCaches func()

	// Confirm asks before downloading a pre-1.2.0 vanilla build, which has no
	// bundled graphics, and blocks until answered. A nil Confirm declines.
	Confirm func(message string) bool

	// OnProcessStarted, when set, receives a function that blocks until the game
	// exits and returns its exit code. When nil, nothing waits on the game.
	OnProcessStarted func(wait func() int)
}

func (d LaunchDeps) status(s string) {
	if d.UpdateStatus != nil {
		d.UpdateStatus(s)
	}
}

func (d LaunchDeps) phase(phase LaunchPhase, status string) {
	if d.OnPhase != nil {
		d.OnPhase(phase, status)
	} else {
		d.status(status)
	}
}

func (d LaunchDeps) failed() {
	if d.OnError != nil {
		d.OnError()
	}
}

func (d LaunchDeps) invalidateCaches() {
	if d.InvalidateCaches != nil {
		d.InvalidateCaches()
	}
}

func (d LaunchDeps) confirm(message string) bool {
	return d.Confirm != nil && d.Confirm(message)
}

// execute starts the game from versionFolder and reports the outcome. ctx must
// not be cancellable, since exec.CommandContext kills the game on cancel.
func (d LaunchDeps) execute(ctx context.Context, versionFolder string, profile domain.Profile, client string) LaunchResult {
	started, wait := platform.StartOpenTTD(ctx, versionFolder, profile, d.Config.DocsBasePath, ClientSupportsCompanyPassword(client), d.Observer)
	if !started {
		d.status(messages.Text("launch.start_failed"))
		d.failed()
		return LaunchStartError
	}
	d.status(messages.Text("launch.command_sent"))
	if d.OnProcessStarted != nil {
		d.OnProcessStarted(wait)
	}
	return LaunchStarted
}

func (d LaunchDeps) startProfile(ctx context.Context, folder string, profile domain.Profile, client, status string) LaunchResult {
	d.phase(LaunchFinishing, status)
	if errors.Is(ctx.Err(), context.Canceled) {
		d.Observer.LogImportant(messages.Text("logs.cancelled_before_start"))
		d.status(messages.Text("launch.cancelled"))
		d.failed()
		return LaunchCancelled
	}
	return d.execute(context.Background(), folder, profile, client)
}

// LaunchProfile runs the resolve, ensure-installed and start pipeline for one
// profile. ctx covers only the version check and the download, and the Cancel
// button cancels it. The game starts on its own context, as execute requires.
func LaunchProfile(ctx context.Context, profile domain.Profile, deps LaunchDeps) LaunchResult {
	deps.status(messages.Text("launch.resolving_profile"))
	deps.Observer.LogImportant(messages.Text("logs.launching_profile", messages.Values{"Profile": profile.Name}))
	deps.Observer.LogVerbose(messages.Text("logs.profile_config", messages.Values{"Version": profile.Version, "Save": profile.SavePath, "Server": profile.ServerIpPort, "Company": profile.ServerCompanyNumber}))

	requested := strings.TrimSpace(profile.Version)
	version := requested
	client := EffectiveClient(profile.Client, deps.Config.DefaultClient)

	if client == "custom" {
		folder := strings.TrimSpace(profile.CustomExecutablePath)
		if folder == "" {
			deps.status(messages.Text("launch.custom_path_required"))
			deps.Observer.LogImportant(messages.Text("logs.custom_path_required"))
			deps.failed()
			return LaunchProfileError
		}
		if _, err := os.Stat(folder); err != nil {
			deps.status(messages.Text("launch.custom_path_missing"))
			deps.Observer.LogImportant(messages.Text("logs.custom_folder_missing", messages.Values{"Folder": folder, "Cause": err}))
			deps.failed()
			return LaunchProfileError
		}
		deps.Observer.LogVerbose(messages.Text("logs.using_custom_folder", messages.Values{"Folder": folder}))
		return deps.startProfile(ctx, folder, profile, client, messages.Text("launch.starting_custom"))
	}

	isLatestRequest := IsLatestVersion(requested)
	latestTrack := LatestTrack(client, requested)

	if isLatestRequest {
		deps.status(messages.Text("launch.resolving_latest", messages.Values{"Client": client, "Track": latestTrack}))
		deps.Observer.LogImportant(messages.Text("launch.resolving_latest", messages.Values{"Client": client, "Track": latestTrack}))
		version = platform.CheckForNewVersionForClientTrack(ctx, client, deps.Config, latestTrack, deps.Logger)
		if errors.Is(ctx.Err(), context.Canceled) {
			// Abort here; falling back to a local install would show "Launched"
			// after the user clicked Cancel.
			deps.Observer.LogImportant(messages.Text("logs.version_cancelled"))
			deps.status(messages.Text("launch.cancelled"))
			deps.failed()
			return LaunchCancelled
		}
		if version == "" {
			deps.Observer.LogImportant(messages.Text("logs.offline_fallback"))
			deps.status(messages.Text("launch.offline_fallback"))
			// Pick by version, as the status dot does; by mod time a re-downloaded
			// older build would win.
			versionFolder := HighestInstalledFolderInRoot(deps.Config, client, latestTrack)
			if versionFolder == "" {
				deps.status(messages.Text("launch.offline_no_install"))
				deps.Observer.LogImportant(messages.Text("logs.offline_no_install"))
				deps.failed()
				return LaunchVersionError
			}
			deps.Observer.LogVerbose(messages.Text("logs.using_local_folder", messages.Values{"Folder": versionFolder}))
			return deps.startProfile(ctx, versionFolder, profile, client, messages.Text("launch.starting_local"))
		}
	}
	if requested != "" && !isLatestRequest {
		deps.status(messages.Text("launch.requested_version", messages.Values{"Client": client, "Version": version}))
		deps.Observer.LogImportant(messages.Text("launch.requested_version", messages.Values{"Client": client, "Version": version}))
	}

	deps.status(messages.Text("launch.finding_install"))
	versionFolder := platform.FindVersionFolderClient(platform.ClientDownloadDir(deps.Config, client), version, client, deps.Config)
	if versionFolder == "" {
		deps.status(messages.Text("launch.preparing_download"))
		deps.Observer.LogImportant(messages.Text("logs.downloading_version", messages.Values{"Version": version, "Client": client}))
		// Pre-1.2.0 vanilla builds have no bundled graphics.
		if (client == "vanilla" || client == "vanilla-nightly") && platform.VanillaNeedsBaseSetWarning(version) {
			if !deps.confirm(veryOldVersionWarning(version)) {
				deps.Observer.LogImportant(messages.Text("logs.manual_setup_cancelled", messages.Values{"Version": version}))
				deps.status(messages.Text("launch.manual_setup_cancelled"))
				deps.failed()
				return LaunchCancelled
			}
		}
		callbacks := platform.DownloadCallbacks{
			Progress: deps.OnProgress,
			OnPhase: func(phase platform.DownloadPhase) {
				switch phase {
				case platform.Downloading:
					deps.phase(LaunchDownloading, messages.Text("launch.downloading"))
				case platform.Extracting:
					deps.phase(LaunchExtracting, messages.Text("launch.extracting"))
				}
			},
		}
		if !platform.DownloadAndExtractVersionForClientWithLogger(ctx, version, client, deps.Config, deps.Logger, &callbacks) {
			if errors.Is(ctx.Err(), context.Canceled) {
				deps.status(messages.Text("launch.cancelled"))
				deps.Observer.LogImportant(messages.Text("logs.download_cancelled", messages.Values{"Version": version}))
				deps.failed()
				return LaunchCancelled
			}
			deps.status(messages.Text("launch.download_failed", messages.Values{"Version": version}))
			deps.Observer.LogImportant(messages.Text("logs.download_failed", messages.Values{"Version": version, "Client": client}))
			deps.failed()
			return LaunchVersionError
		}
		// The new folder makes the status dot cache stale, whichever view is showing.
		deps.phase(LaunchFinishing, messages.Text("launch.finding_download"))
		deps.invalidateCaches()
		versionFolder = platform.FindVersionFolderClient(platform.ClientDownloadDir(deps.Config, client), version, client, deps.Config)
		if versionFolder == "" {
			deps.status(messages.Text("launch.download_folder_missing"))
			deps.Observer.LogImportant(messages.Text("logs.download_folder_missing"))
			deps.failed()
			return LaunchVersionError
		}
	}

	deps.Observer.LogVerbose(messages.Text("logs.using_version_folder", messages.Values{"Folder": versionFolder}))
	return deps.startProfile(ctx, versionFolder, profile, client, messages.Text("launch.starting_game"))
}

// LaunchInstalledFolder starts the game from folder at the main menu, with no
// profile settings. It skips version matching, so two same-version installs that
// differ only by OS tag stay distinct.
func LaunchInstalledFolder(folder, client string, deps LaunchDeps) LaunchResult {
	if _, err := os.Stat(folder); err != nil {
		deps.status(messages.Text("launch.install_missing"))
		deps.Observer.LogImportant(messages.Text("logs.install_missing", messages.Values{"Folder": folder, "Cause": err}))
		deps.failed()
		return LaunchProfileError
	}
	deps.Observer.LogImportant(messages.Text("logs.launch_installed", messages.Values{"Folder": folder}))
	deps.status(messages.Text("launch.starting_game"))
	return deps.execute(context.Background(), folder, domain.Profile{}, client)
}

// veryOldVersionWarning is the Confirm text for a pre-1.2.0 download, shared by
// the GUI dialog and the headless refusal.
func veryOldVersionWarning(version string) string {
	return messages.Text("launch.legacy_warning", messages.Values{"Version": version})
}
