package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"golang.org/x/mod/semver"

	"runttd/internal/domain"
	"runttd/internal/messages"
)

// runttdReleasesURL is the GitHub API endpoint for RunTTD's own latest release.
const runttdReleasesURL = "https://api.github.com/repos/tabytac/RunTTD/releases/latest"

// LatestRunTTDRelease returns the latest RunTTD release tag and its release page
// URL, or any transport, status or decode error.
func LatestRunTTDRelease(ctx context.Context) (tag string, htmlURL string, err error) {
	return latestReleaseFrom(ctx, runttdReleasesURL)
}

// latestReleaseFrom is LatestRunTTDRelease against an explicit URL, for tests.
func latestReleaseFrom(ctx context.Context, url string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", messages.Wrap("updates.request_failed", err, nil)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", "", messages.Wrap("updates.fetch_failed", err, nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", errors.New(messages.Text("updates.http_error", messages.Values{"Status": resp.StatusCode}))
	}
	var info domain.ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return "", "", messages.Wrap("updates.parse_failed", err, nil)
	}
	return info.TagName, info.HTMLURL, nil
}

// IsNewerVersion reports whether latest is a strictly greater semantic version
// than current. A non-semver input such as "dev" returns false, so dev builds and
// unparseable tags never prompt for an update.
func IsNewerVersion(current, latest string) bool {
	cur := normalizeSemver(current)
	lat := normalizeSemver(latest)
	if !semver.IsValid(cur) || !semver.IsValid(lat) {
		return false
	}
	return semver.Compare(cur, lat) < 0
}

// normalizeSemver ensures a leading "v" so golang.org/x/mod/semver accepts it.
func normalizeSemver(v string) string {
	v = strings.TrimSpace(v)
	// Keep "" rather than produce a bare "v"; callers treat "" as invalid, so no prompt.
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") {
		return "v" + v
	}
	return v
}
