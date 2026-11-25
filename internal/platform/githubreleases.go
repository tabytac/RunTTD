package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"runttd/internal/domain"
)

var httpClient = &http.Client{
	Timeout: 15 * time.Second,
}

// findReleaseAsset returns the URL and name of the first archive asset matching an
// alias, trying aliases in order, or empty strings if none match.
func findReleaseAsset(assets []domain.ReleaseAsset, aliases []string) (url, name string) {
	for _, alias := range aliases {
		if alias == "" {
			continue
		}
		for _, a := range assets {
			n := strings.ToLower(a.Name)
			if !(strings.HasSuffix(n, ".zip") || strings.HasSuffix(n, ".tar.xz") || strings.HasSuffix(n, ".dmg")) {
				continue
			}
			if strings.Contains(n, alias) {
				return a.BrowserDownloadURL, a.Name
			}
		}
	}
	return "", ""
}

// FetchAvailableVersions returns the 20 most recent JGRPP release tags without the "jgrpp-" prefix.
func FetchAvailableVersions(ctx context.Context, config *domain.Config) ([]string, error) {
	repoURL := fmt.Sprintf("%s/releases?per_page=20", config.JgrppApiUrl)

	resp, err := doGETWithRetry(ctx, httpClient, repoURL)
	if err != nil {
		return nil, fmt.Errorf("failed to get release info: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("failed to get release info: HTTP %d", resp.StatusCode)
	}

	var releases []domain.ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("failed to parse release info: %w", err)
	}

	versions := make([]string, 0, len(releases))
	for _, release := range releases {
		versions = append(versions, strings.TrimPrefix(release.TagName, "jgrpp-"))
	}
	return versions, nil
}

// CheckForNewVersion returns the version suffix of the latest JGRPP release tag, or ""
// on failure. The reason goes to logger, which may be nil, never to stdout, which the
// windowsgui build discards.
func CheckForNewVersion(ctx context.Context, config *domain.Config, logger *Logger) string {
	logf := func(format string, args ...any) {
		if logger != nil {
			logger.Append(fmt.Sprintf(format, args...))
		}
	}
	repoURL := fmt.Sprintf("%s/releases/latest", config.JgrppApiUrl)

	resp, err := doGETWithRetry(ctx, httpClient, repoURL)
	if err != nil {
		logf("Failed to get latest release info: %v", err)
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		logf("Failed to get latest release info: HTTP %d", resp.StatusCode)
		return ""
	}

	var releaseInfo domain.ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&releaseInfo); err != nil {
		logf("Failed to parse latest release info: %v", err)
		return ""
	}

	parts := strings.Split(releaseInfo.TagName, "-")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}

// DownloadAndExtractVersionWithLogger installs a JGRPP version into the jgrpp download
// directory, logging any failure. It reports whether the version is installed.
func DownloadAndExtractVersionWithLogger(ctx context.Context, version string, config *domain.Config, logger *Logger, progress ProgressFunc) bool {
	logf := func(format string, args ...any) {
		if logger != nil {
			logger.Append(fmt.Sprintf(format, args...))
		}
	}

	repoURL := fmt.Sprintf("%s/releases/tags/jgrpp-%s", config.JgrppApiUrl, version)
	downloadDir := ClientDownloadDir(config, "jgrpp")

	resp, err := doGETWithRetry(ctx, httpClient, repoURL)
	if err != nil {
		logf("Failed to look up JGRPP release %s: %v", version, err)
		return false
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		logf("Failed to look up JGRPP release %s: HTTP %d", version, resp.StatusCode)
		return false
	}

	var releaseInfo domain.ReleaseInfo
	decodeErr := json.NewDecoder(resp.Body).Decode(&releaseInfo)
	resp.Body.Close()
	if decodeErr != nil {
		logf("Failed to parse JGRPP release info: %v", decodeErr)
		return false
	}

	osType := resolveOSType(config)
	aliases := ClientPlatformAliases(config)
	tagName := releaseInfo.TagName
	extractedFolder := fmt.Sprintf("openttd-%s-%s", tagName, osType)
	if _, err := os.Stat(filepath.Join(downloadDir, extractedFolder)); err == nil {
		return true
	}

	downloadURL, assetName := findReleaseAsset(releaseInfo.Assets, aliases)
	if downloadURL == "" {
		logf("No downloadable asset found for %s (OS type %s)", tagName, osType)
		return false
	}

	archivePath := filepath.Join(downloadDir, assetName)
	logf("Downloading version: %s", tagName)

	if err := os.MkdirAll(downloadDir, 0755); err != nil {
		logf("Failed to create download directory %s: %v", downloadDir, err)
		return false
	}

	if err := downloadAndExtractTo(ctx, downloadClient, downloadURL, archivePath, downloadDir, osType, logger, progress); err != nil {
		logf("Failed to install %s: %v", assetName, err)
		return false
	}
	return true
}
