package platform

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"runttd/internal/domain"
	"runttd/internal/messages"
)

// ProcessObserver receives the log output and start notification of a launched game.
type ProcessObserver interface {
	LogVerbose(msg string)
	LogImportant(msg string)
	OnStarted()
}

// outputDrainTimeout bounds the wait for output after the game exits. A program the game
// started, such as a browser, can inherit its pipes and hold them open for hours.
var outputDrainTimeout = 5 * time.Second

// FindGameExecutable returns the OpenTTD executable a launch from folder would run,
// or "" when it holds none.
func FindGameExecutable(folder string) string {
	exePath := filepath.Join(folder, gameExeName)
	// A folder of the same name, such as the Linux user-data folder, is not the game.
	if info, err := os.Stat(exePath); err == nil && !info.IsDir() {
		return exePath
	}
	return findBundledGame(folder)
}

// ErrNoExecutePermission means the game was found but its file may not be run.
var ErrNoExecutePermission = errors.New("no execute permission")

// neverStarted is the wait function handed back for a game that never ran.
func neverStarted() int { return -1 }

// StartOpenTTD starts the game and returns an optional, repeatable wait function that
// returns the exit code, or -1 if the game never started or was signalled. The error
// can name the executable or its folder, but never the arguments, which hold passwords.
// DETACHED_PROCESS only detaches the console, so the parent keeps the handle a wait needs.
func StartOpenTTD(
	ctx context.Context,
	versionFolder string,
	profile domain.Profile,
	docsBasePath string,
	allowCompanyPassword bool,
	obs ProcessObserver,
) (func() int, error) {
	var saveFile string

	switch profile.LaunchMode {
	case "file", "folder":
		if profile.SavePath != "" {
			gamePath := ResolveProfileSavePath(docsBasePath, profile.SavePath)

			info, err := os.Stat(gamePath)
			if err == nil {
				if info.IsDir() {
					saveFile = FindLatestSaveFile(gamePath, profile.AutoLatestFilter, profile.SaveSearchSubfolders)
				} else {
					saveFile = gamePath
				}
			} else {
				obs.LogImportant(messages.Text("logs.save_missing", messages.Values{"Path": gamePath, "Cause": err}))
			}
		}
	}

	exePath := FindGameExecutable(versionFolder)
	if exePath == "" {
		obs.LogImportant(messages.Text(missingGameMessage, messages.Values{"Folder": versionFolder}))
		return neverStarted, errors.New(messages.Text("launch.no_executable", messages.Values{"Folder": versionFolder}))
	}
	exePath, err := filepath.Abs(exePath)
	if err != nil {
		return neverStarted, err
	}
	if MissingExecutePermission(exePath) {
		err := messages.Wrap("launch.no_execute_permission", ErrNoExecutePermission, messages.Values{"Path": exePath})
		obs.LogImportant(messages.Text("logs.start_failed", messages.Values{"Cause": err}))
		return neverStarted, err
	}

	configPath := ResolveProfileConfigOverride(docsBasePath, profile.ConfigFilePath)

	args, options, hasExtraArgs := buildLaunchArgs(profile, saveFile, configPath, allowCompanyPassword)

	cmd := exec.CommandContext(ctx, exePath, args...)
	obs.LogVerbose(messages.Text("logs.command", messages.Values{
		"Path": exePath, "Options": strings.Join(options, " "), "HasExtraArgs": hasExtraArgs,
	}))
	cmd.SysProcAttr = GetDetachedSysProcAttr()

	stdout, stdoutWriter := io.Pipe()
	stderr, stderrWriter := io.Pipe()
	cmd.Stdout, cmd.Stderr = stdoutWriter, stderrWriter
	cmd.WaitDelay = outputDrainTimeout

	keepRunningWithoutReader()
	if err := cmd.Start(); err != nil {
		obs.LogImportant(messages.Text("logs.start_failed", messages.Values{"Cause": err}))
		return neverStarted, err
	}

	obs.LogImportant(messages.Text("logs.game_started"))
	obs.OnStarted()

	var readers sync.WaitGroup
	readers.Go(func() { readGameOutput(stdout, obs.LogVerbose) })
	readers.Go(func() {
		readGameOutput(stderr, func(line string) {
			obs.LogVerbose(messages.Text("logs.game_stderr", messages.Values{"Line": line}))
		})
	})
	exited := make(chan struct{})
	exitCode := -1
	go func() {
		err := cmd.Wait()
		stdoutWriter.Close()
		stderrWriter.Close()
		readers.Wait()
		if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
			obs.LogImportant(messages.Text("logs.game_exit_error", messages.Values{"Cause": err}))
		} else {
			obs.LogVerbose(messages.Text("logs.game_exited"))
		}
		if cmd.ProcessState != nil {
			exitCode = cmd.ProcessState.ExitCode()
		}
		close(exited) // publishes exitCode to every waiter, however late
	}()
	return func() int {
		<-exited
		return exitCode
	}, nil
}

func readGameOutput(stream io.Reader, logLine func(string)) {
	reader := bufio.NewReader(stream)
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			logLine(strings.TrimSuffix(line, "\r"))
		}
		if err != nil {
			return
		}
	}
}

// ResolveProfileSavePath resolves a profile's save target as launch does, joining a
// relative path under <docsBase>/save. Callers pass a non-empty savePath.
func ResolveProfileSavePath(docsBase, savePath string) string {
	if filepath.IsAbs(savePath) {
		return savePath
	}
	return filepath.Join(docsBase, "save", savePath)
}

// ResolveProfileConfigOverride resolves a profile's -c override, or "" when unset.
// A relative path is joined under docsBase.
func ResolveProfileConfigOverride(docsBase, raw string) string {
	p := strings.TrimSpace(raw)
	if p != "" && !filepath.IsAbs(p) && docsBase != "" {
		p = filepath.Join(docsBase, p)
	}
	return p
}

// buildLaunchArgs assembles the OpenTTD arguments for a profile from the resolved
// saveFile and configPath. allowCompanyPassword gates the JGRPP-only -P flag;
// callers pass app.ClientSupportsCompanyPassword for the effective client.
func buildLaunchArgs(profile domain.Profile, saveFile, configPath string, allowCompanyPassword bool) (args, options []string, hasExtraArgs bool) {
	// Only launcher-supplied option names are safe for the command summary.
	addOption := func(name string, values ...string) {
		args = append(args, name)
		args = append(args, values...)
		options = append(options, name)
	}

	var finalIpPort string
	if profile.LaunchMode == "multiplayer" {
		finalIpPort = profile.ServerIpPort
	}

	if finalIpPort != "" {
		nArg := finalIpPort
		if profile.ServerCompanyNumber != "" {
			nArg = fmt.Sprintf("%s#%s", finalIpPort, profile.ServerCompanyNumber)
		}
		addOption("-n", nArg)

		if profile.ServerPassword != "" {
			addOption("-p", profile.ServerPassword)
		}
		if profile.ServerCompanyPassword != "" && allowCompanyPassword {
			addOption("-P", profile.ServerCompanyPassword)
		}
	}

	if saveFile != "" {
		addOption("-g", saveFile)
	}

	if configPath != "" {
		addOption("-c", configPath)
	}

	if profile.NoConfigSave {
		addOption("-x")
	}

	switch strings.ToUpper(strings.TrimSpace(profile.NewGRFScanMode)) {
	case "Q":
		addOption("-Q")
	case "QQ":
		addOption("-QQ")
	}

	// Toggling extra args off skips them but keeps their text on the profile.
	if profile.ExtraArgs != "" && !profile.ExtraArgsDisabled {
		fields := stripDedicatedConfigArgs(splitExtraArgs(profile.ExtraArgs))
		args = append(args, fields...)
		hasExtraArgs = len(fields) > 0
	}

	return args, options, hasExtraArgs
}

func splitExtraArgs(text string) []string {
	if !strings.ContainsRune(text, '"') {
		return strings.Fields(text)
	}
	var fields []string
	var field strings.Builder
	quoted, started := false, false
	for _, r := range text {
		switch {
		case r == '"':
			quoted = !quoted
			started = true
		case !quoted && unicode.IsSpace(r):
			if started {
				fields = append(fields, field.String())
				field.Reset()
				started = false
			}
		default:
			field.WriteRune(r)
			started = true
		}
	}
	if started {
		fields = append(fields, field.String())
	}
	return fields
}

// dedicatedConfigFlags maps each flag stripped from extra args to whether it also
// consumes the next argument, as -c does. They match in any case, except that -X is
// OpenTTD's own option to skip the global folders, not a second -x.
var dedicatedConfigFlags = map[string]bool{
	"-x":  false,
	"-c":  true,
	"-q":  false,
	"-qq": false,
}

func stripDedicatedConfigArgs(fields []string) []string {
	filtered := make([]string, 0, len(fields))
	skipNext := false

	for _, field := range fields {
		if skipNext {
			skipNext = false
			continue
		}

		lower := strings.ToLower(field)
		if takesValue, drop := dedicatedConfigFlags[lower]; drop && field != "-X" {
			skipNext = takesValue
			continue
		}
		if strings.HasPrefix(lower, "-c=") {
			continue
		}
		filtered = append(filtered, field)
	}

	return filtered
}
