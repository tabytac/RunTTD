package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"runttd/internal/domain"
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

// LaunchDeps carries everything the launch pipeline needs from its caller, so
// the pipeline itself stays free of any UI. Observer must not be nil; every
// callback may be, and is then skipped.
type LaunchDeps struct {
	Config   *domain.Config
	Logger   *platform.Logger         // the download helper's log sink
	Observer platform.ProcessObserver // pipeline log lines plus the game's lifecycle callbacks

	UpdateStatus func(status string)
	OnProgress   platform.ProgressFunc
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
		d.status("Failed: OpenTTD did not start")
		d.failed()
		return LaunchStartError
	}
	d.status("Launch command sent")
	if d.OnProcessStarted != nil {
		d.OnProcessStarted(wait)
	}
	return LaunchStarted
}

// LaunchProfile runs the resolve, ensure-installed and start pipeline for one
// profile. ctx covers only the version check and the download, and the Cancel
// button cancels it. The game starts on its own context, as execute requires.
func LaunchProfile(ctx context.Context, profile domain.Profile, deps LaunchDeps) LaunchResult {
	deps.status("Resolving profile and version")
	deps.Observer.LogImportant(fmt.Sprintf("Launching profile %q", profile.Name))
	deps.Observer.LogVerbose(fmt.Sprintf("Profile config: version=%q savePath=%q server=%q company=%q", profile.Version, profile.SavePath, profile.ServerIpPort, profile.ServerCompanyNumber))

	requested := strings.TrimSpace(profile.Version)
	version := requested
	client := EffectiveClient(profile.Client, deps.Config.DefaultClient)

	if client == "custom" {
		folder := strings.TrimSpace(profile.CustomExecutablePath)
		if folder == "" {
			deps.status("Failed: custom executable folder is not set")
			deps.Observer.LogImportant("The custom client has no executable folder set.")
			deps.failed()
			return LaunchProfileError
		}
		if _, err := os.Stat(folder); err != nil {
			deps.status("Failed: custom executable folder does not exist")
			deps.Observer.LogImportant(fmt.Sprintf("Custom executable folder not found: %s (%v)", folder, err))
			deps.failed()
			return LaunchProfileError
		}
		deps.Observer.LogVerbose(fmt.Sprintf("Using custom executable folder: %s", folder))
		deps.status("Starting OpenTTD from the custom folder")
		return deps.execute(context.Background(), folder, profile, client)
	}

	isLatestRequest := IsLatestVersion(requested)
	latestTrack := LatestTrack(client, requested)

	if isLatestRequest {
		deps.status(fmt.Sprintf("Resolving the latest %s version on the %s track", client, latestTrack))
		deps.Observer.LogImportant(fmt.Sprintf("Resolving the latest %s version on the %s track", client, latestTrack))
		version = platform.CheckForNewVersionForClientTrack(ctx, client, deps.Config, latestTrack, deps.Logger)
		if errors.Is(ctx.Err(), context.Canceled) {
			// Abort here; falling back to a local install would show "Launched"
			// after the user clicked Cancel.
			deps.Observer.LogImportant("Cancelled: version check was cancelled by the user.")
			deps.status("Cancelled")
			deps.failed()
			return LaunchCancelled
		}
		if version == "" {
			deps.Observer.LogImportant("Could not reach the download server to check for a newer version. Using the latest local install instead.")
			deps.status("Update check unavailable, possibly offline. Using the latest local install")
			// Pick by version, as the status dot does; by mod time a re-downloaded
			// older build would win.
			versionFolder := HighestInstalledFolderInRoot(deps.Config, client, latestTrack)
			if versionFolder == "" {
				deps.status("Failed: offline, and no local install of this client")
				deps.Observer.LogImportant("No local install of this client was found, and the download server could not be reached.")
				deps.failed()
				return LaunchVersionError
			}
			deps.Observer.LogVerbose(fmt.Sprintf("Using latest local version folder: %s", versionFolder))
			deps.status("Starting OpenTTD from the latest local install")
			return deps.execute(context.Background(), versionFolder, profile, client)
		}
	}
	if requested != "" && !isLatestRequest {
		deps.status(fmt.Sprintf("Using requested %s version %s", client, version))
		deps.Observer.LogImportant(fmt.Sprintf("Using requested %s version %s", client, version))
	}

	deps.status("Looking for the local version folder")
	versionFolder := platform.FindVersionFolderClient(platform.ClientDownloadDir(deps.Config, client), version, client, deps.Config)
	if versionFolder == "" {
		deps.status("Version not found locally, downloading")
		deps.Observer.LogImportant(fmt.Sprintf("Version %s is not installed. Downloading it for %s.", version, client))
		// Pre-1.2.0 vanilla builds have no bundled graphics.
		if (client == "vanilla" || client == "vanilla-nightly") && platform.VanillaNeedsBaseSetWarning(version) {
			if !deps.confirm(veryOldVersionWarning(version)) {
				deps.Observer.LogImportant(fmt.Sprintf("Cancelled: %s needs manual setup before it can run.", version))
				deps.status("Cancelled: the version needs manual setup")
				deps.failed()
				return LaunchCancelled
			}
		}
		if !platform.DownloadAndExtractVersionForClientWithLogger(ctx, version, client, deps.Config, deps.Logger, deps.OnProgress) {
			if errors.Is(ctx.Err(), context.Canceled) {
				deps.status("Cancelled")
				deps.Observer.LogImportant(fmt.Sprintf("Cancelled: download of version %s was cancelled by the user.", version))
				deps.failed()
				return LaunchCancelled
			}
			deps.status(fmt.Sprintf("Failed: download of version %s did not complete", version))
			deps.Observer.LogImportant(fmt.Sprintf("Failed to download version %s for client %s.", version, client))
			deps.failed()
			return LaunchVersionError
		}
		// The new folder makes the status dot cache stale, whichever view is showing.
		deps.invalidateCaches()
		deps.status("Download complete, resolving extracted folder")
		versionFolder = platform.FindVersionFolderClient(platform.ClientDownloadDir(deps.Config, client), version, client, deps.Config)
		if versionFolder == "" {
			deps.status("Failed: downloaded version folder could not be located")
			deps.Observer.LogImportant("Could not find the downloaded version folder.")
			deps.failed()
			return LaunchVersionError
		}
	}

	// When the version was already installed, no step above checked ctx, so check
	// for a cancel here before starting.
	if errors.Is(ctx.Err(), context.Canceled) {
		deps.Observer.LogImportant("Cancelled: launch was cancelled by the user before starting OpenTTD.")
		deps.status("Cancelled")
		deps.failed()
		return LaunchCancelled
	}

	deps.Observer.LogVerbose(fmt.Sprintf("Using version folder: %s", versionFolder))
	deps.status("Starting OpenTTD")
	return deps.execute(context.Background(), versionFolder, profile, client)
}

// LaunchInstalledFolder starts the game from folder at the main menu, with no
// profile settings. It skips version matching, so two same-version installs that
// differ only by OS tag stay distinct.
func LaunchInstalledFolder(folder, client string, deps LaunchDeps) LaunchResult {
	if _, err := os.Stat(folder); err != nil {
		deps.status("Failed: install folder does not exist")
		deps.Observer.LogImportant(fmt.Sprintf("Install folder not found: %s (%v)", folder, err))
		deps.failed()
		return LaunchProfileError
	}
	deps.Observer.LogImportant(fmt.Sprintf("Launching installed version directly: %s", folder))
	deps.status("Starting OpenTTD")
	return deps.execute(context.Background(), folder, domain.Profile{}, client)
}

// veryOldVersionWarning is the Confirm text for a pre-1.2.0 download, shared by
// the GUI dialog and the headless refusal.
func veryOldVersionWarning(version string) string {
	return fmt.Sprintf("OpenTTD %s needs manual setup before it will run through RunTTD. "+
		"Versions before 1.2.0 don't include free graphics, so you'll need original "+
		"Transport Tycoon Deluxe data files to play. Some old releases also lack builds for many systems.", version)
}
