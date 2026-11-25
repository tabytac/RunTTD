package app

import (
	"context"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"runttd/internal/domain"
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

// ClientLatestForTrack returns the newest upstream tag for clientID on track, or
// "" on error.
func ClientLatestForTrack(ctx context.Context, clientID, track string, cfg *domain.Config) string {
	// The status dot polls this, so it must not log.
	return platform.CheckForNewVersionForClientTrack(ctx, clientID, cfg, track, nil)
}

// HighestInstalledFolderInRoot is HighestInstalledFolder limited to track and to
// the client's own download root, the one FindVersionFolderClient scans. The status
// dot uses it so a folder misplaced under another client's root can't split its answers.
func HighestInstalledFolderInRoot(cfg *domain.Config, client, track string) string {
	root := platform.ClientDownloadDir(cfg, client)
	aliases := platform.ClientPlatformAliases(cfg)
	var best domain.InstalledVersion
	found := false
	for _, v := range platform.ScanInstalledVersions(cfg) {
		if v.Client != client {
			continue
		}
		if filepath.Dir(v.Path) != root {
			continue
		}
		if !platform.FolderMatchesAnyAlias(strings.ToLower(filepath.Base(v.Path)), aliases) {
			continue
		}
		if track == "stable" && platform.IsPreReleaseVersion(v.Version) {
			continue
		}
		if !found || compareVersions(v.Version, best.Version) > 0 {
			best = v
			found = true
		}
	}
	if found {
		return best.Path
	}
	return ""
}

// highestInstalledByClient returns each client's highest-version install on the
// configured platform, so the launch target beats an alphabetically earlier OS build.
func highestInstalledByClient(cfg *domain.Config, stableOnly bool) map[string]domain.InstalledVersion {
	aliases := platform.ClientPlatformAliases(cfg)
	out := map[string]domain.InstalledVersion{}
	for _, v := range platform.ScanInstalledVersions(cfg) {
		if v.Client == "" {
			continue
		}
		if !platform.FolderMatchesAnyAlias(strings.ToLower(filepath.Base(v.Path)), aliases) {
			continue
		}
		if stableOnly && platform.IsPreReleaseVersion(v.Version) {
			continue
		}
		cur, ok := out[v.Client]
		if !ok || compareVersions(v.Version, cur.Version) > 0 {
			out[v.Client] = v
		}
	}
	return out
}

// HighestInstalledFolder returns the highest-version install for client on the
// configured platform across every track, or "". It ignores mod time, which a
// later re-download of an older version would win.
func HighestInstalledFolder(cfg *domain.Config, client string) string {
	if v, ok := highestInstalledByClient(cfg, false)[client]; ok {
		return v.Path
	}
	return ""
}

// BuildLibrary annotates each installed version with the profiles that would launch
// it; an empty ReferencedBy marks an unused folder. A latest profile maps to the
// highest installed version, as an online launch would. ctx is unused.
func BuildLibrary(ctx context.Context, cfg *domain.Config) []domain.LibraryEntry {
	scanned := platform.ScanInstalledVersions(cfg)

	anyByClient := highestInstalledByClient(cfg, false)
	stableByClient := highestInstalledByClient(cfg, true)

	refs := map[string][]string{} // folder path to profile names
	for _, p := range cfg.Profiles {
		client := EffectiveClient(p.Client, cfg.DefaultClient)
		if client == "custom" {
			continue
		}
		version := strings.TrimSpace(p.Version)
		var folder string
		if IsLatestVersion(version) {
			// A latest-stable profile launches the newest stable, never a higher beta.
			byClient := anyByClient
			if LatestTrack(client, version) == "stable" {
				byClient = stableByClient
			}
			if v, ok := byClient[client]; ok {
				folder = v.Path
			}
		} else {
			folder = platform.FindVersionFolderClient(platform.ClientDownloadDir(cfg, client), version, client, cfg)
		}
		if folder != "" {
			refs[folder] = append(refs[folder], p.Name)
		}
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

// compareVersions compares dotted numeric versions, treating missing parts as 0 so
// "1.0" equals "1.0.0". A non-numeric part falls back to a whole-string compare.
func compareVersions(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		var ae, be error
		if i < len(pa) {
			ai, ae = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			bi, be = strconv.Atoi(pb[i])
		}
		if ae != nil || be != nil {
			return strings.Compare(a, b)
		}
		if ai != bi {
			if ai < bi {
				return -1
			}
			return 1
		}
	}
	return 0
}
