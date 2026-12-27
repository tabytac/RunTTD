package platform

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"runttd/internal/domain"
	"runttd/internal/messages"
)

// DefaultOSType returns the release asset OS tag for the running platform.
func DefaultOSType() string {
	switch runtime.GOOS {
	case "windows":
		switch runtime.GOARCH {
		case "386":
			return "windows-win32"
		case "arm64":
			return "windows-arm64"
		default:
			return "windows-win64"
		}
	case "darwin":
		return "macos-universal"
	default:
		return "linux-generic-amd64"
	}
}

// resolveOSType returns the lowercased OS tag, or the detected default when blank.
// Match assets against it, never raw cfg.OSType, since an empty tag substring-matches everything.
func resolveOSType(cfg *domain.Config) string {
	var osType string
	if cfg != nil {
		osType = strings.TrimSpace(cfg.OSType)
	}
	if osType == "" {
		osType = DefaultOSType()
	}
	return strings.ToLower(osType)
}

// clientPlatformAliasOverrides holds the order-critical alias chains, canonical first. Only
// Windows gets cross-arch fallbacks, run via WOW64 or emulation. Matching uses strings.Contains,
// so the bare "win32" for 0.1.0's assets must stay last or it shadows "windows-win32".
var clientPlatformAliasOverrides = map[string][]string{
	"windows-win64":   {"windows-win64", "mingw-win64", "windows-win32", "win32"},
	"windows-win32":   {"windows-win32", "mingw-win32", "win32"},
	"windows-arm64":   {"windows-arm64", "windows-win64", "windows-win32", "win32"},
	"macos-universal": {"macos-universal", "macosx-universal"},
}

func ClientPlatformAliases(cfg *domain.Config) []string {
	osType := resolveOSType(cfg)
	if aliases, ok := clientPlatformAliasOverrides[osType]; ok {
		return aliases
	}
	return []string{osType}
}

// FolderPlatformRank returns the first matching alias index, or -1 for an incompatible folder.
func FolderPlatformRank(name string, aliases []string) int {
	for rank, alias := range aliases {
		alias = strings.ToLower(strings.TrimSpace(alias))
		if alias == "" {
			continue
		}
		if strings.Contains(name, alias) {
			return rank
		}
	}
	return -1
}

// canonicalOSTag maps the bare "win32" filename alias to the folder tag "windows-win32";
// other tags pass through.
func canonicalOSTag(tag string) string {
	if tag == "win32" {
		return "windows-win32"
	}
	return tag
}

// osTagStart marks where the OS tag begins in an extracted folder name; the
// version slice runs from "openttd-" to this boundary.
var osTagStart = regexp.MustCompile(`-(?:windows|mingw|macos|macosx|linux)\b`)

// jgrppOSTagStart is osTagStart for jgrpp. It ignores case because jgrpp's MINGW
// builds tag their OS in upper case, as in MINGW-winNN.
var jgrppOSTagStart = regexp.MustCompile(`(?i)-(?:windows|mingw|macos|macosx|linux)\b`)

// jgrppVersionMatchesFolder applies the VersionMatchesFolder rule to jgrpp, comparing
// the slice between "jgrpp-" and the OS tag. A pin on "0.46.1" never matches "0.46.12",
// and "0.66" never matches "0.66-rc1".
func jgrppVersionMatchesFolder(name, version string) bool {
	idx := strings.Index(name, "jgrpp-")
	if idx < 0 {
		return false
	}
	n := name[idx+len("jgrpp-"):]
	if loc := jgrppOSTagStart.FindStringIndex(n); loc != nil {
		n = n[:loc[0]]
	}
	return n == version
}

// VersionMatchesFolder reports whether a vanilla folder is exactly the requested
// version. It compares the slice between "openttd-" and the OS tag, so "1.2.0"
// never matches a "1.2.0-beta1" folder.
func VersionMatchesFolder(name, version string) bool {
	n := strings.TrimPrefix(name, "openttd-")
	if loc := osTagStart.FindStringIndex(n); loc != nil {
		n = n[:loc[0]]
	}
	return n == version
}

func ClientDownloadDir(cfg *domain.Config, client string) string {
	if cfg == nil {
		return ""
	}
	if cfg.SubfolderPerClient && client != "" {
		return filepath.Join(cfg.ParentDir, client)
	}
	return cfg.ParentDir
}

// logExtractOutput logs each non-empty line of extractor output; logger may be nil.
func logExtractOutput(logger *Logger, out []byte) {
	if logger == nil || len(out) == 0 {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		logger.Append(messages.Text("logs.extract_output", messages.Values{"Line": line}))
	}
}

// runExtractor runs cmd with no console window and logs its output. It fails early
// if tool is not on PATH.
func runExtractor(tool, archivePath string, cmd *exec.Cmd, logger *Logger) error {
	if _, err := exec.LookPath(tool); err != nil {
		return errors.New(messages.Text("extract.missing_tool", messages.Values{"Tool": tool, "Archive": filepath.Base(archivePath)}))
	}
	cmd.SysProcAttr = GetNoWindowSysProcAttr()
	out, err := cmd.CombinedOutput()
	logExtractOutput(logger, out)
	if err != nil {
		return messages.Wrap("extract.tool_failed", err, messages.Values{"Archive": filepath.Base(archivePath), "Tool": tool})
	}
	return nil
}

// hasTarExt reports whether name is a tarball tar can auto-decompress.
func hasTarExt(name string) bool {
	return strings.HasSuffix(name, ".tar.xz") ||
		strings.HasSuffix(name, ".tar.bz2") ||
		strings.HasSuffix(name, ".tar.gz")
}

// ExtractArchive extracts a tarball, zip or dmg into destDir with the platform's own tools.
func ExtractArchive(archivePath, destDir string, logger *Logger) error {
	if hasTarExt(archivePath) {
		cmd := exec.Command("tar", "-xf", archivePath, "-C", destDir)
		return runExtractor("tar", archivePath, cmd, logger)
	}
	if strings.HasSuffix(archivePath, ".dmg") {
		return ExtractDMG(archivePath, destDir)
	}
	// .zip
	if runtime.GOOS == "windows" {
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
	cmd := exec.Command("unzip", "-q", archivePath, "-d", destDir)
	return runExtractor("unzip", archivePath, cmd, logger)
}

// ExtractDMG mounts a DMG and copies its .app bundles into a folder under destDir
// named after the image.
func ExtractDMG(dmgPath, destDir string) error {
	if _, err := exec.LookPath("hdiutil"); err != nil {
		return errors.New(messages.Text("extract.missing_tool", messages.Values{"Tool": "hdiutil", "Archive": filepath.Base(dmgPath)}))
	}
	mountPoint, err := os.MkdirTemp("", "runttd_dmg_mount_")
	if err != nil {
		return messages.Wrap("extract.mount_dir_failed", err, nil)
	}
	defer func() {
		_ = exec.Command("hdiutil", "detach", mountPoint, "-quiet").Run()
		_ = os.RemoveAll(mountPoint)
	}()

	attachCmd := exec.Command("hdiutil", "attach", "-nobrowse", "-mountpoint", mountPoint, dmgPath)
	attachCmd.SysProcAttr = GetNoWindowSysProcAttr()
	if err := attachCmd.Run(); err != nil {
		return messages.Wrap("extract.mount_failed", err, nil)
	}

	baseName := filepath.Base(dmgPath)
	baseName = strings.TrimSuffix(baseName, ".dmg")
	outputDir := filepath.Join(destDir, baseName)
	_ = os.MkdirAll(outputDir, 0755)

	entries, err := os.ReadDir(mountPoint)
	if err != nil {
		return messages.Wrap("extract.read_dmg_failed", err, nil)
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasSuffix(entry.Name(), ".app") {
			src := filepath.Join(mountPoint, entry.Name())
			dst := filepath.Join(outputDir, entry.Name())
			cpCmd := exec.Command("cp", "-R", src, dst)
			cpCmd.SysProcAttr = GetNoWindowSysProcAttr()
			if err := cpCmd.Run(); err != nil {
				return messages.Wrap("extract.copy_failed", err, messages.Values{"Entry": entry.Name()})
			}
		}
	}
	return nil
}

// FindVersionFolderClient returns the folder in parentDir holding client's version for
// this platform, or "" if none.
func FindVersionFolderClient(parentDir, version, client string, cfg *domain.Config) string {
	entries, err := os.ReadDir(parentDir)
	if err != nil {
		return ""
	}

	platformAliases := ClientPlatformAliases(cfg)
	bestRank := len(platformAliases)
	var bestFolder string

	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue // skip .extract- and .bak- temp dirs
		}
		name := entry.Name()
		switch client {
		case "jgrpp":
			if !jgrppVersionMatchesFolder(name, version) {
				continue
			}
		case "vanilla", "vanilla-nightly":
			if !strings.Contains(strings.ToLower(name), "openttd") || !VersionMatchesFolder(name, version) {
				continue
			}
		default:
			if strings.Contains(name, version) {
				return filepath.Join(parentDir, name)
			}
			continue
		}
		rank := FolderPlatformRank(strings.ToLower(name), platformAliases)
		if rank >= 0 && rank < bestRank {
			bestRank = rank
			bestFolder = filepath.Join(parentDir, name)
		}
	}
	return bestFolder
}

// FindLatestSaveFile returns the most recently modified file in gamePath matching
// filter. includeSubfolders searches the whole tree; directory symlinks are never followed.
func FindLatestSaveFile(gamePath string, filter string, includeSubfolders bool) string {
	var latestFile string
	var latestTime time.Time

	_ = filepath.WalkDir(gamePath, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip an unreadable entry rather than abort the search
		}
		if entry.IsDir() {
			if !includeSubfolders && path != gamePath {
				return fs.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))

		match := false
		switch filter {
		case "sav":
			match = ext == ".sav"
		case "scn":
			match = ext == ".scn"
		default: // "both" or empty
			match = ext == ".sav" || ext == ".scn"
		}

		if match {
			info, err := entry.Info()
			if err != nil {
				return nil
			}
			if info.ModTime().After(latestTime) {
				latestTime = info.ModTime()
				latestFile = path
			}
		}
		return nil
	})
	return latestFile
}

const configFileName = "runttd-config.json"

// ResolveConfigPath returns the Application Support config inside a macOS app bundle.
// Elsewhere it returns the first existing config next to the executable, in its
// parent folder, or in the working folder; with none, see pickConfigPath.
func ResolveConfigPath() string {
	if dir, ok := bundleConfigDir(); ok {
		return bundleConfigPath(dir)
	}
	var exeDir string
	if exePath, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exePath)
	}
	wd, _ := os.Getwd()
	return pickConfigPath(exeDir, wd, exeDir != "" && isTempDir(exeDir))
}

// pickConfigPath checks the exe folder first, since profile shortcuts start there,
// then its parent, so dev builds such as dist/smoke/<name>/ share one config. A new
// config goes next to the exe, unless go run built it in a temp folder it deletes.
func pickConfigPath(exeDir, wd string, exeIsTemp bool) string {
	var candidates []string
	if exeDir != "" {
		candidates = append(candidates, filepath.Join(exeDir, configFileName), filepath.Join(filepath.Dir(exeDir), configFileName))
	}
	if wd != "" {
		candidates = append(candidates, filepath.Join(wd, configFileName))
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	switch {
	case exeDir != "" && (!exeIsTemp || wd == ""):
		return filepath.Join(exeDir, configFileName)
	case wd != "":
		return filepath.Join(wd, configFileName)
	}
	return configFileName
}

// isTempDir reports whether dir sits inside the system temp folder or GOTMPDIR,
// where go run and go test put their builds.
func isTempDir(dir string) bool {
	dir = resolvedPath(dir)
	for _, root := range []string{os.TempDir(), os.Getenv("GOTMPDIR")} {
		if root == "" {
			continue
		}
		rel, err := filepath.Rel(resolvedPath(root), dir)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// resolvedPath expands symlinks, and Windows short names, so two spellings of one
// folder compare equal. A path that cannot be resolved is returned as given.
func resolvedPath(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return p
}

// bundleConfigPath creates the config folder first, since neither the config save
// nor the log creates missing folders. A failure surfaces as a failed save.
func bundleConfigPath(dir string) string {
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, configFileName)
}

// ResolveLogPath returns the log.txt path next to the config file.
func ResolveLogPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "log.txt")
}
