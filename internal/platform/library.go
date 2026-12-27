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

// DirSize sums the sizes of all regular files under root, skipping unreadable entries.
func DirSize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// managedRoots returns the distinct per-client download directories.
func managedRoots(cfg *domain.Config) []string {
	if cfg == nil {
		return nil
	}
	seen := map[string]bool{}
	var roots []string
	for _, client := range []string{"jgrpp", "vanilla", "vanilla-nightly"} {
		dir := ClientDownloadDir(cfg, client)
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		roots = append(roots, dir)
	}
	return roots
}

// holdsDocsBase reports whether path is cfg.DocsBasePath or one of its ancestors,
// comparing resolved paths too so an alias of the user-data folder still counts.
func holdsDocsBase(cfg *domain.Config, path string) bool {
	if cfg == nil || strings.TrimSpace(cfg.DocsBasePath) == "" {
		return false
	}
	docs, err := filepath.Abs(strings.TrimSpace(cfg.DocsBasePath))
	if err != nil {
		return false
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return false
	}
	if PathWithin(path, docs) {
		return true
	}
	resolvedDocs, err := ResolveExistingPath(docs)
	if err != nil {
		return false
	}
	resolved, err := ResolveExistingPath(path)
	return err == nil && PathWithin(resolved, resolvedDocs)
}

// isUserContent reports whether path is a folder of the user's own, such as save, when
// the user-data folder doubles as a download root.
func isUserContent(cfg *domain.Config, path string) bool {
	name := filepath.Base(path)
	if cfg == nil || classifyClientFolder(name, parseVersionFromName(name)) != "" {
		return false
	}
	docs, err := os.Stat(strings.TrimSpace(cfg.DocsBasePath))
	if err != nil {
		return false
	}
	parent, err := os.Stat(filepath.Dir(path))
	return err == nil && os.SameFile(docs, parent)
}

// PathWithin reports lexical containment of target in dir, including equality.
func PathWithin(dir, target string) bool {
	rel, err := filepath.Rel(dir, target)
	return err == nil && filepath.IsLocal(rel)
}

// DeleteInstalledVersion removes path only if it is a direct child of a managed
// download root, never a root itself, anything deeper or outside one, or user data.
// A deeper path could pass through a junction out of the root.
func DeleteInstalledVersion(cfg *domain.Config, path string) error {
	abs, err := managedChildPath(cfg, path)
	if err != nil {
		return err
	}
	if isUserContent(cfg, abs) {
		return errors.New(messages.Text("library.user_data_path", messages.Values{"Path": abs}))
	}
	return os.RemoveAll(abs)
}

func managedChildPath(cfg *domain.Config, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", messages.Wrap("library.invalid_path", err, nil)
	}
	if holdsDocsBase(cfg, abs) {
		return "", errors.New(messages.Text("library.user_data_path", messages.Values{"Path": abs}))
	}
	for _, root := range managedRoots(cfg) {
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(rootAbs, abs)
		if err != nil || rel == "." || !filepath.IsLocal(rel) || filepath.Base(rel) != rel {
			continue
		}
		return abs, nil
	}
	return "", errors.New(messages.Text("library.unmanaged_path", messages.Values{"Path": abs}))
}

// Only MkdirTemp's numeric suffix belongs to RunTTD.
var downloadTempName = regexp.MustCompile(`^\.(download|extract|bak)-[0-9]{1,10}$`)

func sweepDownloads(cfg *domain.Config, dir string, logger *Logger) {
	logFailure := func(path string, err error) {
		if logger != nil {
			logger.Append(messages.Text("logs.download_recovery_failed", messages.Values{"Path": path, "Cause": err}))
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		logFailure(dir, err)
		return
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		logFailure(dir, err)
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !downloadTempName.MatchString(name) {
			continue
		}
		path := filepath.Join(dir, name)
		if _, err := managedChildPath(cfg, path); err != nil {
			logFailure(path, err)
			continue
		}
		if strings.HasPrefix(name, ".bak-") {
			if err := recoverBackup(cfg, root, name, logger); err != nil {
				logFailure(path, err)
				continue
			}
		}
		if err := root.RemoveAll(name); err != nil {
			logFailure(path, err)
		} else if logger != nil {
			logger.Append(messages.Text("logs.download_removed", messages.Values{"Path": path}))
		}
	}
}

// A failed rollback can leave the only copy here. Keep ambiguous layouts
// and never count a file or a junction as a replacement install.
func recoverBackup(cfg *domain.Config, root *os.Root, name string, logger *Logger) error {
	entries, err := fs.ReadDir(root.FS(), name)
	if err != nil || len(entries) == 0 {
		return err
	}
	dst := entries[0].Name()
	if len(entries) != 1 || !entries[0].IsDir() || strings.HasPrefix(dst, ".") || !isPlainFileName(dst) || !installOSTokenRe.MatchString(dst) {
		return fs.ErrInvalid
	}
	path, err := managedChildPath(cfg, filepath.Join(root.Name(), dst))
	if err != nil {
		return err
	}
	info, err := root.Lstat(dst)
	if err == nil {
		if !info.IsDir() {
			return fs.ErrExist
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	if err := root.Rename(filepath.Join(name, dst), dst); err != nil {
		return err
	}
	if logger != nil {
		logger.Append(messages.Text("logs.download_restored", messages.Values{"Install": path, "Path": filepath.Join(root.Name(), name)}))
	}
	return nil
}

var versionRe = regexp.MustCompile(`(\d+\.\d+(?:\.\d+)?)`)

// nightlyDateTokenRe captures the YYYYMMDD build date of a nightly folder name.
var nightlyDateTokenRe = regexp.MustCompile(`(?i)^openttd-((?:19|20)\d{6})`)

// installOSTokenRe finds the OS token that ensureOSTag guarantees in every folder
// the downloaders create.
var installOSTokenRe = regexp.MustCompile(`(?i)-(?:windows|mingw|macos|macosx|linux)-`)

// osTagRe matches the trailing OS tag. Its linux branch accepts any variant ending in
// a known arch, such as generic, dedicated, debian-* or ubuntu-*.
var osTagRe = regexp.MustCompile(`(?i)-(windows-(?:win64|win32|arm64)|mingw-(?:win64|win32)|linux-[a-z0-9-]+-(?:amd64|arm64|i386)|macos-universal)$`)

// classifyClientFolder returns the client a folder belongs to, or "" if unrecognised.
// A name without a version and an OS token, such as the Documents\OpenTTD user-data
// folder, is never an install.
func classifyClientFolder(name, version string) string {
	lname := strings.ToLower(name)
	if version == "" || !installOSTokenRe.MatchString(lname) {
		return ""
	}
	if strings.Contains(lname, "jgrpp") {
		return "jgrpp"
	}
	if strings.Contains(lname, "openttd") {
		if nightlyDateTokenRe.MatchString(name) {
			return "vanilla-nightly"
		}
		return "vanilla"
	}
	return ""
}

// ScanInstalledVersions returns one InstalledVersion per immediate subfolder of
// the managed download directories, with Client empty when unrecognised. It skips
// user data, so the library can never offer it for deletion.
func ScanInstalledVersions(cfg *domain.Config) []domain.InstalledVersion {
	var out []domain.InstalledVersion
	seen := map[string]bool{} // a path may appear under two roots
	for _, root := range managedRoots(cfg) {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() || strings.HasPrefix(name, ".") {
				continue // skip .extract- and .bak- temp dirs
			}
			path := filepath.Join(root, name)
			if seen[path] {
				continue
			}
			seen[path] = true
			if holdsDocsBase(cfg, path) || isUserContent(cfg, path) {
				continue
			}
			info, err := entry.Info()
			var modTime time.Time
			if err == nil {
				modTime = info.ModTime()
			}
			size, _ := DirSize(path)
			version := parseVersionFromName(name)
			out = append(out, domain.InstalledVersion{
				Path:      path,
				Client:    classifyClientFolder(name, version),
				Version:   version,
				OSTag:     parseOSTag(name),
				SizeBytes: size,
				ModTime:   modTime,
			})
		}
	}
	return out
}

// parseVersionFromName returns a nightly's build date as YYYY-MM-DD, else the text
// from the dotted version to the OS tag, so suffixes such as 16.0-beta2 survive.
func parseVersionFromName(name string) string {
	if m := nightlyDateTokenRe.FindStringSubmatch(name); len(m) == 2 {
		d := m[1]
		return d[0:4] + "-" + d[4:6] + "-" + d[6:8]
	}
	loc := versionRe.FindStringIndex(name)
	if loc == nil {
		return ""
	}
	end := len(name)
	if tag := osTagRe.FindStringIndex(name); tag != nil && tag[0] > loc[0] {
		end = tag[0]
	}
	return name[loc[0]:end]
}

// VersionFromFolder returns the version the library shows for an install folder path.
func VersionFromFolder(path string) string {
	return parseVersionFromName(filepath.Base(path))
}

// IsPreReleaseVersion reports whether a version tag is a beta or release candidate,
// which the stable track never resolves to.
func IsPreReleaseVersion(version string) bool {
	lower := strings.ToLower(version)
	return strings.Contains(lower, "-rc") || strings.Contains(lower, "beta")
}

// parseOSTag returns the lowercased trailing OS tag, or "" if absent.
func parseOSTag(name string) string {
	m := osTagRe.FindStringSubmatch(name)
	if len(m) == 2 {
		return strings.ToLower(m[1])
	}
	return ""
}

// linuxFileManagers are tried in order when xdg-open has no directory handler, as
// under WSLg, which ships no desktop session or file manager.
var linuxFileManagers = []string{"nautilus", "dolphin", "thunar", "nemo", "pcmanfm", "caja"}

// RevealInFileManager opens path in the OS file manager. It must not set the
// no-window SysProcAttr, which hides the Explorer window; Start still returns nil,
// so the click does nothing.
func RevealInFileManager(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return revealLinux(path)
	}
}

// revealFileLinuxTarget returns the parent directory of path, since Linux file
// managers lack a portable select flag.
func revealFileLinuxTarget(path string) string {
	return filepath.Dir(path)
}

// RevealFileInFileManager opens the folder containing path with the file selected
// on Windows and macOS; on Linux it only opens the folder.
func RevealFileInFileManager(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", "/select,"+path).Start()
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	default:
		return revealLinux(revealFileLinuxTarget(path))
	}
}

// revealLinux tries xdg-open, then each of linuxFileManagers. It waits on xdg-open
// so a non-zero "no handler" exit counts as failure.
func revealLinux(path string) error {
	if _, err := exec.LookPath("xdg-open"); err == nil {
		if err := exec.Command("xdg-open", path).Run(); err == nil {
			return nil
		}
	}
	for _, fm := range linuxFileManagers {
		if _, err := exec.LookPath(fm); err != nil {
			continue
		}
		if err := exec.Command(fm, path).Start(); err == nil {
			return nil
		}
	}
	return errors.New(messages.Text("library.no_file_manager", messages.Values{"Path": path, "Managers": strings.Join(linuxFileManagers, ", ")}))
}
