package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/ncruces/zenity"

	"runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
	fyneuipkg "runttd/internal/ui/fyne"
)

// Version is the release tag, set at build time with -ldflags "-X main.Version=<tag>".
// Local builds keep "dev", which hides the update indicator.
var Version = "dev"

// Exit codes a script can branch on. Under --wait, a run that starts the game
// returns the game's own exit code instead, which may reuse these values.
const (
	exitOK           = 0
	exitUsage        = 1 // invalid flags, a startup failure, or a game with no readable exit code
	exitNoProfile    = 2 // --profile matched no profile, or more than one
	exitProfileSetup = 3 // the profile's custom executable folder is unusable
	exitVersion      = 4 // the version could not be resolved, downloaded, or located
	exitDeclined     = 5 // launch declined because the build needs manual setup first
	exitNotStarted   = 6 // the install is present but OpenTTD did not start
)

var usageText = messages.Text("cli.help")

type cliOptions struct {
	profile     string
	headless    bool
	notify      bool
	wait        bool
	showVersion bool
}

// parseArgs parses the command line and rejects meaningless flag combinations.
// It returns flag.ErrHelp for --help and prints nothing, so the caller can send
// help to stdout and errors to stderr.
func parseArgs(args []string) (cliOptions, error) {
	var opts cliOptions
	fs := flag.NewFlagSet("RunTTD", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fs.StringVar(&opts.profile, "profile", "", messages.Text("cli.flag_profile"))
	fs.StringVar(&opts.profile, "p", "", messages.Text("cli.flag_profile_short"))
	fs.BoolVar(&opts.headless, "headless", false, messages.Text("cli.flag_headless"))
	fs.BoolVar(&opts.headless, "no-gui", false, messages.Text("cli.flag_no_gui"))
	fs.BoolVar(&opts.notify, "notify", false, messages.Text("cli.flag_notify"))
	fs.BoolVar(&opts.wait, "wait", false, messages.Text("cli.flag_wait"))
	fs.BoolVar(&opts.showVersion, "version", false, messages.Text("cli.flag_version"))

	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if rest := fs.Args(); len(rest) > 0 {
		return opts, errors.New(messages.Text("cli.unexpected_argument", messages.Values{"Argument": rest[0]}))
	}
	opts.profile = strings.TrimSpace(opts.profile)
	if opts.headless && opts.profile == "" {
		return opts, errors.New(messages.Text("cli.profile_required"))
	}
	if opts.wait && !opts.headless {
		return opts, errors.New(messages.Text("cli.wait_requires_headless"))
	}
	if opts.notify && !opts.headless {
		return opts, errors.New(messages.Text("cli.notify_requires_headless"))
	}
	return opts, nil
}

// resolveProfileIndex returns the index of the profile a --profile value names.
// An exact name wins, else a unique case-insensitive match. Anything else is an
// error, so a typo never launches the wrong profile.
func resolveProfileIndex(profiles []domain.Profile, name string) (int, error) {
	var exact, folded []int
	for i, p := range profiles {
		switch candidate := strings.TrimSpace(p.Name); {
		case candidate == name:
			exact = append(exact, i)
		case strings.EqualFold(candidate, name):
			folded = append(folded, i)
		}
	}
	matches := exact
	if len(matches) == 0 {
		matches = folded
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return -1, errors.New(messages.Text("cli.no_named_profile", messages.Values{"Name": name, "Profiles": namesOf(profiles, nil)}))
	default:
		return -1, errors.New(messages.Text("cli.ambiguous_profile", messages.Values{"Name": name, "Profiles": namesOf(profiles, matches)}))
	}
}

// namesOf lists the profile names at the given indices, or all of them when idx is nil.
func namesOf(profiles []domain.Profile, idx []int) string {
	var names []string
	if idx == nil {
		for _, p := range profiles {
			names = append(names, p.Name)
		}
	} else {
		for _, i := range idx {
			names = append(names, profiles[i].Name)
		}
	}
	if len(names) == 0 {
		return messages.Text("common.none")
	}
	return strings.Join(names, messages.Text("list.separator"))
}

// headlessFailure maps a launch result to the exit code and the one-line reason
// a script sees on stderr. A started launch maps to exitOK and no reason.
func headlessFailure(result app.LaunchResult) (int, string) {
	switch result {
	case app.LaunchProfileError:
		return exitProfileSetup, messages.Text("cli.profile_setup")
	case app.LaunchVersionError:
		return exitVersion, messages.Text("cli.version_setup")
	case app.LaunchDamagedError:
		return exitVersion, messages.Text("cli.download_damaged")
	case app.LaunchCancelled:
		return exitDeclined, messages.Text("cli.setup_declined")
	case app.LaunchStartError:
		return exitNotStarted, messages.Text("cli.open_failed")
	case app.LaunchStarted:
		return exitOK, ""
	default:
		// LaunchStarted has its own case so an unknown LaunchResult lands here as a failure.
		return exitUsage, messages.Text("cli.unknown_launch_state")
	}
}

// consoleObserver is the headless ProcessObserver. Important messages always go
// to the session log; with verbose logging on, every message also goes to stdout.
type consoleObserver struct {
	logger  *platform.Logger
	verbose bool
}

func (o *consoleObserver) LogImportant(msg string) {
	o.logger.Append(msg)
	if o.verbose {
		fmt.Fprintln(os.Stdout, msg)
	}
}

func (o *consoleObserver) LogVerbose(msg string) {
	if !o.verbose {
		return
	}
	o.logger.Append(msg)
	fmt.Fprintln(os.Stdout, msg)
}

func (o *consoleObserver) OnStarted() {}

// launchPipeline holds app.LaunchProfile in a variable so tests can drive
// runHeadless without a network or a real game.
var launchPipeline = app.LaunchProfile

// runHeadless launches one profile with no window and returns the process exit
// code. Progress goes to stdout and failures to stderr, with a dialog if requested.
func runHeadless(cfg *domain.Config, logPath string, profile domain.Profile, opts cliOptions) int {
	logger := platform.NewLogger(cfg.LogToFile, logPath)
	obs := &consoleObserver{logger: logger, verbose: cfg.Verbose}

	var waitForGame func() int
	var startFailure error
	lastStatus := ""
	result := launchPipeline(context.Background(), profile, app.LaunchDeps{
		Config:   cfg,
		Logger:   logger,
		Observer: obs,
		UpdateStatus: func(status string) {
			lastStatus = status
			fmt.Fprintln(os.Stdout, status)
		},
		Confirm: func(message string) bool {
			// No one can answer, and the build needs data files RunTTD can't supply.
			fmt.Fprintln(os.Stderr, message)
			return false
		},
		OnStartFailed:    func(err error) { startFailure = err },
		OnProcessStarted: func(w func() int) { waitForGame = w },
	})
	if code, reason := headlessFailure(result); reason != "" {
		if startFailure != nil {
			reason = messages.Text("cli.open_failed_reason", messages.Values{"Cause": startFailure})
		} else if result == app.LaunchVersionError && lastStatus != "" {
			reason = lastStatus // names the version and why it failed, as the window does
		}
		fmt.Fprintln(os.Stderr, messages.Text("cli.message", messages.Values{"Message": reason}))
		opts.showFailure(reason, "startup.profile_failed_title")
		return code
	}
	if !opts.wait {
		return exitOK
	}
	if code := waitForGame(); code >= 0 {
		return code
	}
	reason := messages.Text("cli.no_game_exit_code")
	fmt.Fprintln(os.Stderr, reason)
	opts.showFailure(reason, "startup.profile_failed_title")
	return exitUsage
}

// defaultConfigPaths resolves the platform-specific default paths. Its GOOS branch
// is the sanctioned exception to build-tagged files, so domain stays platform-free.
func defaultConfigPaths() (parentDir, docsBasePath string) {
	docsBase := platform.GetDocumentsDir()
	ottdDirName := "OpenTTD"
	clientsSuffix := "-Clients"
	if runtime.GOOS == "linux" {
		ottdDirName = "openttd"
		clientsSuffix = "-clients"
	}
	parentDir, docsBasePath = filepath.Join(docsBase, ottdDirName+clientsSuffix), filepath.Join(docsBase, ottdDirName)
	if legacy := platform.LegacyGameDir(); legacy != "" {
		docsBasePath = legacy
	}
	return parentDir, docsBasePath
}

// buildDefaultConfig returns a fresh FirstRun config with platform-appropriate paths.
func buildDefaultConfig() *domain.Config {
	return domain.NewDefaultConfig(defaultConfigPaths())
}

// fillBlankPaths gives a loaded config that lacks its folders the defaults a fresh
// install would show, so setup starts from them rather than from empty fields.
func fillBlankPaths(cfg, defaults *domain.Config) {
	if strings.TrimSpace(cfg.ParentDir) == "" {
		cfg.ParentDir = defaults.ParentDir
	}
	if strings.TrimSpace(cfg.DocsBasePath) == "" {
		cfg.DocsBasePath = defaults.DocsBasePath
	}
}

// folderCheckWait bounds how long an unreachable network drive can hold back the window.
const folderCheckWait = 3 * time.Second

// downloadsIntoDocs is platform.DownloadsIntoDocs for startup. A window opens anyway
// when the disk takes too long; a headless run waits, since the launch needs the folders.
func downloadsIntoDocs(cfg domain.Config, headless bool) bool {
	if headless {
		return platform.DownloadsIntoDocs(&cfg)
	}
	result := make(chan bool, 1)
	go func() { result <- platform.DownloadsIntoDocs(&cfg) }()
	select {
	case into := <-result:
		return into
	case <-time.After(folderCheckWait):
		return false
	}
}

// askForNewParent sends a config that installs into the documents folder back to setup,
// with only the parent folder blanked, and returns the reason for the window and for a
// headless run. Nothing is saved until setup is completed.
func askForNewParent(config *domain.Config) (window, headless string) {
	folders := messages.Values{"Docs": config.DocsBasePath, "Parent": config.ParentDir}
	config.ParentDir = ""
	config.FirstRun = true
	return messages.Text("onboarding.downloads_into_docs", folders), messages.Text("cli.downloads_into_docs", folders)
}

func recoverCorruptConfig(path string) (string, error) {
	base := path + ".broken"
	for n, backup := 1, base; ; n, backup = n+1, fmt.Sprintf("%s.%d", base, n) {
		// Reserve the name before renaming so simultaneous recoveries cannot overwrite it.
		reservation, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := reservation.Close(); err != nil {
			_ = os.Remove(backup)
			return "", err
		}
		if err := os.Rename(path, backup); err != nil {
			_ = os.Remove(backup)
			return "", err
		}
		return backup, nil
	}
}

var nativeErrorDialog = zenity.Error

func (opts cliOptions) showFailure(message, titleKey string) {
	if !opts.headless || opts.notify {
		_ = nativeErrorDialog(message, zenity.Title(messages.Text(titleKey)))
	}
}

// fatalStartup reports a startup failure and exits. setupGuiOutput nulls stderr
// on the -H=windowsgui build, so the native dialog is the only message that
// reaches the user there.
func (opts cliOptions) fatalStartup(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	opts.showFailure(msg, "startup.failed_title")
	os.Exit(exitUsage)
}

// fatalProfile reports a --profile that named nothing usable and exits.
func (opts cliOptions) fatalProfile(msg string, logToFile bool, logPath string) {
	fmt.Fprintln(os.Stderr, messages.Text("cli.message", messages.Values{"Message": msg}))
	if logToFile {
		platform.AppendToLogFileRaw(logPath, msg)
	}
	opts.showFailure(msg, "startup.profile_failed_title")
	os.Exit(exitNoProfile)
}

func main() {
	// Arguments mean console use; a plain double-click stays detached.
	if len(os.Args) > 1 {
		attachParentConsole()
		for _, err := range messages.CatalogErrors() {
			fmt.Fprintln(os.Stderr, err)
		}
	}

	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Print(usageText)
			os.Exit(exitOK)
		}
		fmt.Fprint(os.Stderr, messages.Text("cli.invalid_usage", messages.Values{"Error": err}))
		os.Exit(exitUsage)
	}
	if opts.showVersion {
		fmt.Println(messages.English("cli.version", messages.Values{"Version": Version}))
		os.Exit(exitOK)
	}
	interactive := !opts.headless
	if interactive {
		setupGuiOutput()
	}

	app.RegisterBuiltInClients()

	configPath := platform.ResolveConfigPath()
	logPath := platform.ResolveLogPath(configPath)

	// Load the config before logging starts, since it decides whether file logging is on.
	config, err := domain.LoadConfig(configPath)
	bootstrapFileLog := false
	setupReason, cliSetupReason := "", messages.Text("cli.first_run_required")

	var parseErr *domain.ConfigParseError
	switch {
	case err == nil:
		if config.FirstRun {
			fillBlankPaths(config, buildDefaultConfig())
		} else if downloadsIntoDocs(*config, opts.headless) {
			setupReason, cliSetupReason = askForNewParent(config)
		}
		bootstrapFileLog = config.LogToFile
	case opts.headless && errors.As(err, &parseErr):
		// Leave the file intact for a windowed start to recover.
		opts.fatalStartup(messages.Text("startup.config_unreadable_headless", messages.Values{"Path": configPath, "Cause": parseErr}))
	case errors.Is(err, os.ErrNotExist), errors.As(err, &parseErr):
		// Start from defaults. A corrupt file moves to a backup first so it can't keep failing.
		if errors.As(err, &parseErr) {
			broken, recErr := recoverCorruptConfig(configPath)
			if recErr != nil {
				opts.fatalStartup(messages.Text("startup.config_backup_failed", messages.Values{"Path": configPath, "Cause": recErr}))
			}
			fmt.Fprintln(os.Stderr, messages.Text("startup.config_reset_console", messages.Values{"Path": configPath, "Backup": broken}))
			detail := messages.Text("startup.config_reset_detail", messages.Values{"Backup": broken})
			if interactive {
				_ = zenity.Warning(detail, zenity.Title(messages.Text("startup.config_reset_title")))
			}
		}

		// Not saved here. Onboarding writes it on completion, so quitting setup early
		// leaves no file and setup runs again next launch.
		config = buildDefaultConfig()
		bootstrapFileLog = config.LogToFile
	default:
		opts.fatalStartup(messages.Text("startup.config_load_failed", messages.Values{"Cause": err}))
	}

	if bootstrapFileLog {
		// Headless runs append, so a scheduled run can't wipe the log of an open window.
		if interactive {
			_ = os.WriteFile(logPath, []byte{}, 0644)
		}
		platform.AppendToLogFileRaw(logPath, messages.Text("logs.launcher_start", messages.Values{"Config": configPath}))
		platform.AppendToLogFileRaw(logPath, messages.Text("logs.config_loaded"))
		if opts.headless {
			for _, err := range messages.CatalogErrors() {
				platform.AppendToLogFileRaw(logPath, err.Error())
			}
		}
	}

	defer func() {
		if r := recover(); r != nil {
			message := messages.Text("logs.panic", messages.Values{"Error": r, "Stack": string(debug.Stack())})
			if bootstrapFileLog {
				platform.AppendToLogFileRaw(logPath, message)
			}
			fmt.Fprintln(os.Stderr, message)
			// File logging is off by default and the -H=windowsgui build nulls stderr,
			// so this dialog may be the only sign of a crash.
			detail := messages.Text("startup.crash_detail", messages.Values{"Error": r})
			if bootstrapFileLog {
				detail = messages.Text("startup.crash_logged", messages.Values{"Error": r, "Log": logPath})
			}
			opts.showFailure(detail, "startup.crashed_title")
			os.Exit(exitUsage)
		}
	}()

	launchIdx := -1
	if opts.profile != "" {
		idx, resolveErr := resolveProfileIndex(config.Profiles, opts.profile)
		if resolveErr != nil {
			opts.fatalProfile(resolveErr.Error(), bootstrapFileLog, logPath)
		}
		launchIdx = idx
	}

	// A first-run config holds only defaults. Launching from it would download a
	// client and run with none of the user's settings, or into the user's saves.
	if opts.headless && config.FirstRun {
		opts.fatalProfile(cliSetupReason, bootstrapFileLog, logPath)
	}

	if opts.headless {
		os.Exit(runHeadless(config, logPath, config.Profiles[launchIdx], opts))
	}

	var ui *fyneuipkg.UIManager
	if noDisplay(func() { ui = fyneuipkg.NewUIManager(config, configPath, Version) }) {
		message := messages.Text("startup.no_display")
		fmt.Fprintln(os.Stderr, messages.Text("cli.message", messages.Values{"Message": message}))
		if bootstrapFileLog {
			platform.AppendToLogFileRaw(logPath, message)
		}
		os.Exit(exitUsage)
	}
	for _, err := range messages.CatalogErrors() {
		ui.Logger.Append(err.Error())
	}
	ui.SetupReason = setupReason
	ui.Defaults = domain.NewDefaultConfig(defaultConfigPaths())
	if launchIdx >= 0 {
		ui.ArmLaunchProfile(config.Profiles[launchIdx].Name, false)
	}
	if bootstrapFileLog {
		platform.AppendToLogFileRaw(logPath, messages.Text("logs.ui_starting"))
	}
	ui.Show()
	if bootstrapFileLog {
		platform.AppendToLogFileRaw(logPath, messages.Text("logs.ui_exited"))
	}
}
