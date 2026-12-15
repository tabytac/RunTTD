package platform

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/messages"
)

// ProcessObserver receives the log output and start notification of a launched game.
type ProcessObserver interface {
	LogVerbose(msg string)
	LogImportant(msg string)
	OnStarted()
}

// neverStarted is the wait function handed back for a game that never ran.
func neverStarted() int { return -1 }

// StartOpenTTD starts the game and returns an optional, repeatable wait function that
// returns the exit code, or -1 if the game never started or was signalled.
// DETACHED_PROCESS only detaches the console, so the parent keeps the handle a wait needs.
func StartOpenTTD(
	ctx context.Context,
	versionFolder string,
	profile domain.Profile,
	docsBasePath string,
	allowCompanyPassword bool,
	obs ProcessObserver,
) (bool, func() int) {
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

	exeName := "openttd"
	if runtime.GOOS == "windows" {
		exeName = "openttd.exe"
	}
	exePath := filepath.Join(versionFolder, exeName)
	if _, err := os.Stat(exePath); err != nil {
		// macOS keeps the binary inside an .app bundle.
		if runtime.GOOS == "darwin" {
			appGlob, _ := filepath.Glob(filepath.Join(versionFolder, "*.app", "Contents", "MacOS", "openttd"))
			if len(appGlob) > 0 {
				exePath = appGlob[0]
			} else {
				obs.LogImportant(messages.Text("logs.executable_missing_mac", messages.Values{"Folder": versionFolder}))
				return false, neverStarted
			}
		} else {
			obs.LogImportant(messages.Text("logs.executable_missing", messages.Values{"Folder": versionFolder}))
			return false, neverStarted
		}
	}

	configPath := ResolveProfileConfigOverride(docsBasePath, profile.ConfigFilePath)

	args := buildLaunchArgs(profile, saveFile, configPath, allowCompanyPassword)

	cmd := exec.CommandContext(ctx, exePath, args...)
	if len(args) > 0 {
		obs.LogVerbose(messages.Text("logs.command", messages.Values{"Path": exePath, "Args": args}))
	} else {
		obs.LogVerbose(messages.Text("logs.command_no_args", messages.Values{"Path": exePath}))
	}
	cmd.SysProcAttr = GetDetachedSysProcAttr()

	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()

	if err := cmd.Start(); err != nil {
		obs.LogImportant(messages.Text("logs.start_failed", messages.Values{"Cause": err}))
		return false, neverStarted
	}

	obs.LogImportant(messages.Text("logs.game_started"))
	obs.OnStarted()

	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			obs.LogVerbose(scanner.Text())
		}
	}()
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			obs.LogVerbose(messages.Text("logs.game_stderr", messages.Values{"Line": scanner.Text()}))
		}
	}()
	exited := make(chan struct{})
	exitCode := -1
	go func() {
		if err := cmd.Wait(); err != nil {
			obs.LogImportant(messages.Text("logs.game_exit_error", messages.Values{"Cause": err}))
		} else {
			obs.LogVerbose(messages.Text("logs.game_exited"))
		}
		if cmd.ProcessState != nil {
			exitCode = cmd.ProcessState.ExitCode()
		}
		close(exited) // publishes exitCode to every waiter, however late
	}()
	return true, func() int {
		<-exited
		return exitCode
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
func buildLaunchArgs(profile domain.Profile, saveFile, configPath string, allowCompanyPassword bool) []string {
	var args []string

	var finalIpPort string
	if profile.LaunchMode == "multiplayer" {
		finalIpPort = profile.ServerIpPort
	}

	if finalIpPort != "" {
		nArg := finalIpPort
		if profile.ServerCompanyNumber != "" {
			nArg = fmt.Sprintf("%s#%s", finalIpPort, profile.ServerCompanyNumber)
		}
		args = append(args, "-n", nArg)

		if profile.ServerPassword != "" {
			args = append(args, "-p", profile.ServerPassword)
		}
		if profile.ServerCompanyPassword != "" && allowCompanyPassword {
			args = append(args, "-P", profile.ServerCompanyPassword)
		}
	}

	if saveFile != "" {
		args = append(args, "-g", saveFile)
	}

	if configPath != "" {
		args = append(args, "-c", configPath)
	}

	if profile.NoConfigSave {
		args = append(args, "-x")
	}

	switch strings.ToUpper(strings.TrimSpace(profile.NewGRFScanMode)) {
	case "Q":
		args = append(args, "-Q")
	case "QQ":
		args = append(args, "-QQ")
	}

	// Toggling extra args off skips them but keeps their text on the profile.
	if profile.ExtraArgs != "" && !profile.ExtraArgsDisabled {
		fields := stripDedicatedConfigArgs(strings.Fields(profile.ExtraArgs))
		args = append(args, fields...)
	}

	return args
}

// dedicatedConfigFlags maps each flag stripped from extra args to whether it also
// consumes the next argument, as -c does.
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
		if takesValue, drop := dedicatedConfigFlags[lower]; drop {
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
