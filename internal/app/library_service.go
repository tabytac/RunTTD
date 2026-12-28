package app

import (
	"cmp"
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// IsLatestVersion reports whether a profile version means "track the newest"
// rather than a pinned tag. It matches every alias the launch path and profile
// editor accept, ignoring case.
func IsLatestVersion(version string) bool {
	switch strings.ToLower(strings.TrimSpace(version)) {
	case "", "latest", "latest-stable", "latest-testing", "latest (stable)", "latest (testing)":
		return true
	default:
		return false
	}
}

// EffectiveClient returns profileClient, else defaultClient, else "jgrpp". The
// launch path, library and status dot must all use it, because the shipped
// default profile has no client.
func EffectiveClient(profileClient, defaultClient string) string {
	if c := strings.TrimSpace(profileClient); c != "" {
		return c
	}
	if c := strings.TrimSpace(defaultClient); c != "" {
		return c
	}
	return "jgrpp"
}

// ClientSupportsCompanyPassword reports whether a client accepts the JGRPP-only
// -P company password flag. Custom returns true because the user's binary may be
// a JGRPP build.
func ClientSupportsCompanyPassword(clientID string) bool {
	switch clientID {
	case "jgrpp", "custom":
		return true
	default: // vanilla, vanilla-nightly, empty, unknown
		return false
	}
}

// LatestTrack returns "testing" for latest-testing or any nightly latest, else
// "stable". The launch path resolves against this track; pinned versions ignore it.
func LatestTrack(client, version string) string {
	track := "stable"
	switch strings.ToLower(strings.TrimSpace(version)) {
	case "latest-testing", "latest (testing)":
		track = "testing"
	}
	if client == "vanilla-nightly" && IsLatestVersion(version) {
		track = "testing"
	}
	return track
}

// TrackName is what messages call a track LatestTrack returned.
func TrackName(track string) string {
	if track == "testing" {
		return messages.Text("track.testing")
	}
	return messages.Text("track.stable")
}

// ClientLatestForTrack returns the newest upstream tag for clientID on track, or
// "" on error.
func ClientLatestForTrack(ctx context.Context, clientID, track string, cfg *domain.Config) string {
	// The status dot polls this, so it must not log.
	return platform.CheckForNewVersionForClientTrack(ctx, clientID, cfg, track, nil)
}

// HighestInstalledFolderInRoot returns the installed fallback for a latest profile.
func HighestInstalledFolderInRoot(cfg *domain.Config, client, track string) string {
	return highestInstalledFolderInRoot(cfg, platform.ScanInstalledVersions(cfg), client, track)
}

func highestInstalledFolderInRoot(cfg *domain.Config, scanned []domain.InstalledVersion, client, track string) string {
	root := filepath.Clean(platform.ClientDownloadDir(cfg, client))
	return highestInstalledFolder(cfg, scanned, client, root, track)
}

func highestInstalledFolder(cfg *domain.Config, scanned []domain.InstalledVersion, client, root, track string) string {
	aliases := platform.ClientPlatformAliases(cfg)
	var best domain.InstalledVersion
	var bestRank int
	for _, v := range scanned {
		if v.Client == "" || v.Client != client {
			continue
		}
		if root != "" && filepath.Dir(v.Path) != root {
			continue
		}
		rank := platform.FolderPlatformRank(strings.ToLower(filepath.Base(v.Path)), aliases)
		if rank < 0 {
			continue
		}
		if track == "stable" && platform.IsPreReleaseVersion(v.Version) {
			continue
		}
		if best.Path == "" || compareVersions(v.Version, best.Version) > 0 ||
			(v.Version == best.Version && rank < bestRank) {
			best = v
			bestRank = rank
		}
	}
	return best.Path
}

// HighestInstalledFolder returns the highest-version install for client on the
// configured platform across every track, or "". It ignores mod time, which a
// later re-download of an older version would win.
func HighestInstalledFolder(cfg *domain.Config, client string) string {
	return highestInstalledFolder(cfg, platform.ScanInstalledVersions(cfg), client, "", "")
}

// BuildLibrary annotates installed folders with the profiles that depend on them.
// Latest profiles reference their offline fallback.
func BuildLibrary(ctx context.Context, cfg *domain.Config) []domain.LibraryEntry {
	scanned := platform.ScanInstalledVersions(cfg)
	type clientTrack struct{ client, track string }
	latest := map[clientTrack]string{}
	resolvedInstalls := map[string]string{}

	refs := map[string][]string{} // folder path to profile names
	for _, p := range cfg.Profiles {
		addPath := func(path string) {
			addInstallReferences(refs, resolvedInstalls, scanned, p.Name, path)
		}
		if p.SavePath != "" {
			addPath(platform.ResolveProfileSavePath(cfg.DocsBasePath, p.SavePath))
		}
		addPath(platform.ResolveProfileConfigOverride(cfg.DocsBasePath, p.ConfigFilePath))
		client := EffectiveClient(p.Client, cfg.DefaultClient)
		if client == "custom" {
			addPath(strings.TrimSpace(p.CustomExecutablePath))
			continue
		}
		version := strings.TrimSpace(p.Version)
		var folder string
		if IsLatestVersion(version) {
			key := clientTrack{client, LatestTrack(client, version)}
			var ok bool
			folder, ok = latest[key]
			if !ok {
				folder = highestInstalledFolderInRoot(cfg, scanned, key.client, key.track)
				latest[key] = folder
			}
		} else {
			folder = platform.FindVersionFolderClient(platform.ClientDownloadDir(cfg, client), version, client, cfg)
		}
		addPath(folder)
	}

	out := make([]domain.LibraryEntry, 0, len(scanned))
	for _, v := range scanned {
		out = append(out, domain.LibraryEntry{
			InstalledVersion: v,
			ReferencedBy:     refs[v.Path],
		})
	}
	return out
}

func addInstallReferences(refs map[string][]string, resolvedInstalls map[string]string, scanned []domain.InstalledVersion, name, path string) {
	if path == "" {
		return
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return
	}
	resolvedPath, _ := platform.ResolveExistingPath(path)
	for _, v := range scanned {
		install, err := filepath.Abs(v.Path)
		if err != nil {
			continue
		}
		inside := platform.PathWithin(install, path)
		if !inside && resolvedPath != "" {
			resolvedInstall, cached := resolvedInstalls[install]
			if !cached {
				resolvedInstall, _ = platform.ResolveExistingPath(install)
				resolvedInstalls[install] = resolvedInstall
			}
			inside = resolvedInstall != "" && platform.PathWithin(resolvedInstall, resolvedPath)
		}
		if inside && !slices.Contains(refs[v.Path], name) {
			refs[v.Path] = append(refs[v.Path], name)
		}
	}
}

// LibraryGroup holds one client's entries, sorted by version descending.
type LibraryGroup struct {
	Client  string
	Entries []domain.LibraryEntry
}

var libraryGroupOrder = []string{"jgrpp", "vanilla", "vanilla-nightly", ""}

// GroupLibrary partitions entries by client into libraryGroupOrder, each group
// sorted by version descending, then within a version by OS: this machine's build
// first, other platforms next, dedicated servers last.
func GroupLibrary(entries []domain.LibraryEntry, cfg *domain.Config) []LibraryGroup {
	currentOS := platform.ClientPlatformAliases(cfg)[0]
	byClient := map[string][]domain.LibraryEntry{}
	for _, e := range entries {
		byClient[e.Client] = append(byClient[e.Client], e)
	}
	var groups []LibraryGroup
	for _, client := range libraryGroupOrder {
		es := byClient[client]
		if len(es) == 0 {
			continue
		}
		sort.SliceStable(es, func(i, j int) bool {
			if c := compareVersions(es[i].Version, es[j].Version); c != 0 {
				return c > 0
			}
			return osSortRank(es[i].OSTag, currentOS) < osSortRank(es[j].OSTag, currentOS)
		})
		groups = append(groups, LibraryGroup{Client: client, Entries: es})
	}
	return groups
}

func osSortRank(osTag, currentOS string) int {
	switch {
	case strings.Contains(osTag, "dedicated"):
		return 2
	case osTag == currentOS:
		return 0
	default:
		return 1
	}
}

// releaseVersionRe splits a release version into its dotted core and an optional
// beta or RC suffix with its number.
var releaseVersionRe = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)*)(?:-(beta|rc)(\d*))?$`)

// Stages of a release, ordered so a final release outranks its prereleases.
const (
	stageBeta = iota
	stageRC
	stageFinal
)

// parseReleaseVersion returns the numeric core, stage and stage number of a
// version such as 16.0-RC3, or ok false when it has another shape.
func parseReleaseVersion(v string) (core []int, stage, n int, ok bool) {
	m := releaseVersionRe.FindStringSubmatch(v)
	if m == nil {
		return nil, 0, 0, false
	}
	for _, part := range strings.Split(m[1], ".") {
		num, _ := strconv.Atoi(part) // digits only, so only overflow can fail
		core = append(core, num)
	}
	switch strings.ToLower(m[2]) {
	case "beta":
		stage = stageBeta
	case "rc":
		stage = stageRC
	default:
		stage = stageFinal
	}
	n, _ = strconv.Atoi(m[3]) // empty for a final release or an unnumbered stage
	return core, stage, n, true
}

// compareVersions compares the dotted numeric core, treating missing parts as 0 so
// "1.0" equals "1.0.0", then ranks a final release above RC n above beta n. Any
// other shape, such as a nightly date, falls back to a whole-string compare.
func compareVersions(a, b string) int {
	coreA, stageA, nA, okA := parseReleaseVersion(a)
	coreB, stageB, nB, okB := parseReleaseVersion(b)
	if !okA || !okB {
		return strings.Compare(a, b)
	}
	for i := 0; i < max(len(coreA), len(coreB)); i++ {
		var x, y int
		if i < len(coreA) {
			x = coreA[i]
		}
		if i < len(coreB) {
			y = coreB[i]
		}
		if c := cmp.Compare(x, y); c != 0 {
			return c
		}
	}
	if c := cmp.Compare(stageA, stageB); c != 0 {
		return c
	}
	return cmp.Compare(nA, nB)
}
