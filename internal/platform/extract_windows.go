//go:build windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"

	"runttd/internal/messages"
)

func extractZip(archivePath, destDir string, logger *Logger) error {
	// Paths go in through the environment, never the script text: PowerShell also reads
	// U+2018 to U+201B as quotes, so a path quoted in the script can break out of it.
	// Silencing $ProgressPreference keeps the progress bar out of the captured output.
	// Without Stop, Expand-Archive skips a folder it cannot create and still exits 0.
	// Its clean-up then fails too, so print all of $Error to show the first cause.
	script := "$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'; " +
		"try { Expand-Archive -LiteralPath $env:RUNTTD_ARCHIVE -DestinationPath ([WildcardPattern]::Escape($env:RUNTTD_DEST)) -Force } " +
		"catch { $Error | ForEach-Object { \"$_\" }; exit 1 }"
	cmd := exec.Command("powershell", "-NoProfile", "-Command", script)
	cmd.Env = append(os.Environ(), "RUNTTD_ARCHIVE="+archivePath, "RUNTTD_DEST="+destDir)
	cmd.SysProcAttr = GetNoWindowSysProcAttr()
	out, err := cmd.CombinedOutput()
	logExtractOutput(logger, out)
	if err != nil {
		return messages.Wrap("extract.expand_archive_failed", err, messages.Values{"Archive": filepath.Base(archivePath)})
	}
	return nil
}
