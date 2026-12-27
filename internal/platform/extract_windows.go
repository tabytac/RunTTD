//go:build windows

package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"

	"runttd/internal/messages"
)

func extractZip(archivePath, destDir string, logger *Logger) error {
	// Paths go in through the environment, never the script text: PowerShell also reads
	// U+2018 to U+201B as quotes, so a path quoted in the script can break out of it.
	// Silencing $ProgressPreference keeps the progress bar out of the captured output.
	// Without Stop, Expand-Archive skips a folder it cannot create and still exits 0.
	// Its clean-up then fails too, so print all of $Error to show the first cause.
	// The exit code carries a full disk (39 or 112), since the text is in the user's language.
	script := "$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'; " +
		"try { Expand-Archive -LiteralPath $env:RUNTTD_ARCHIVE -DestinationPath ([WildcardPattern]::Escape($env:RUNTTD_DEST)) -Force } " +
		"catch { $Error | ForEach-Object { \"$_\" }; " +
		"foreach ($r in $Error) { for ($e = $r.Exception; $e; $e = $e.InnerException) { if (39, 112 -contains ($e.HResult -band 0xFFFF)) { exit 112 } } }; exit 1 }"
	cmd := exec.Command("powershell", "-NoProfile", "-Command", script)
	cmd.Env = append(os.Environ(), "RUNTTD_ARCHIVE="+archivePath, "RUNTTD_DEST="+destDir)
	cmd.SysProcAttr = GetNoWindowSysProcAttr()
	out, err := cmd.CombinedOutput()
	logExtractOutput(logger, out)
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == int(windows.ERROR_DISK_FULL) {
		err = windows.ERROR_DISK_FULL
	}
	if err != nil {
		return messages.Wrap("extract.expand_archive_failed", err, messages.Values{"Archive": filepath.Base(archivePath)})
	}
	return nil
}
