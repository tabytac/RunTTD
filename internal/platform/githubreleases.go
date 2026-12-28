package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"runttd/internal/domain"
	"runttd/internal/messages"
)

var httpClient = &http.Client{
	Transport:     newReconnectTransport(nil),
	Timeout:       15 * time.Second,
	CheckRedirect: refuseInsecureRedirect,
}

// findReleaseAsset returns the first archive asset matching an alias, trying aliases in
// order, or a zero asset if none match.
func findReleaseAsset(assets []domain.ReleaseAsset, aliases []string) domain.ReleaseAsset {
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
				return a
			}
		}
	}
	return domain.ReleaseAsset{}
}

// FetchAvailableVersions returns the 20 most recent JGRPP release tags without the "jgrpp-" prefix.
func FetchAvailableVersions(ctx context.Context, config *domain.Config) ([]string, error) {
	repoURL := fmt.Sprintf("%s/releases?per_page=20", config.JgrppApiUrl)

	resp, err := doGETWithRetry(ctx, httpClient, repoURL)
	if err != nil {
		return nil, messages.Wrap("jgrpp.fetch_failed", err, nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New(messages.Text("jgrpp.http_error", messages.Values{"Status": resp.StatusCode}))
	}

	var releases []domain.ReleaseInfo
	if err := decodeMetadataJSON(resp.Body, &releases); err != nil {
		return nil, messages.Wrap("jgrpp.parse_failed", err, nil)
	}

	versions := make([]string, 0, len(releases))
	for _, release := range releases {
		versions = append(versions, strings.TrimPrefix(release.TagName, "jgrpp-"))
	}
	return versions, nil
}

// CheckForNewVersion returns the latest JGRPP release tag without "jgrpp-", or ""
// on failure. The reason goes to logger, which may be nil, never to stdout, which the
// windowsgui build discards.
func CheckForNewVersion(ctx context.Context, config *domain.Config, logger *Logger) string {
	logLine := func(line string) {
		if logger != nil {
			logger.Append(line)
		}
	}
	repoURL := fmt.Sprintf("%s/releases/latest", config.JgrppApiUrl)

	resp, err := doGETWithRetry(ctx, httpClient, repoURL)
	if err != nil {
		logLine(messages.Text("logs.latest_jgrpp_fetch_failed", messages.Values{"Cause": err}))
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		logLine(messages.Text("logs.latest_jgrpp_http_error", messages.Values{"Status": resp.StatusCode}))
		return ""
	}

	var releaseInfo domain.ReleaseInfo
	if err := decodeMetadataJSON(resp.Body, &releaseInfo); err != nil {
		logLine(messages.Text("logs.latest_jgrpp_parse_failed", messages.Values{"Cause": err}))
		return ""
	}

	return strings.TrimPrefix(releaseInfo.TagName, "jgrpp-")
}

// DownloadAndExtractVersionWithLogger installs a JGRPP version into the jgrpp download
// directory, logging any failure. It reports whether the version is installed.
func DownloadAndExtractVersionWithLogger(ctx context.Context, version string, config *domain.Config, logger *Logger, callbacks *DownloadCallbacks) bool {
	logLine := func(line string) {
		if logger != nil {
			logger.Append(line)
		}
	}

	repoURL := fmt.Sprintf("%s/releases/tags/jgrpp-%s", config.JgrppApiUrl, version)
	downloadDir := ClientDownloadDir(config, "jgrpp")

	resp, err := doGETWithRetry(ctx, httpClient, repoURL)
	if err != nil {
		logLine(messages.Text("logs.jgrpp_lookup_failed", messages.Values{"Version": version, "Cause": err}))
		callbacks.failed(err)
		return false
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		logLine(messages.Text("logs.jgrpp_lookup_http_error", messages.Values{"Version": version, "Status": resp.StatusCode}))
		callbacks.failed(errors.New(messages.Text("download.http_status", messages.Values{"Status": resp.StatusCode})))
		return false
	}

	var releaseInfo domain.ReleaseInfo
	decodeErr := decodeMetadataJSON(resp.Body, &releaseInfo)
	resp.Body.Close()
	if decodeErr != nil {
		logLine(messages.Text("logs.jgrpp_parse_failed", messages.Values{"Cause": decodeErr}))
		callbacks.failed(decodeErr)
		return false
	}

	osType := resolveOSType(config)
	aliases := ClientPlatformAliases(config)
	tagName := releaseInfo.TagName
	extractedFolder := fmt.Sprintf("openttd-%s-%s", tagName, osType)
	if _, err := os.Stat(filepath.Join(downloadDir, extractedFolder)); err == nil {
		return true
	}

	assets := make([]domain.ReleaseAsset, 0, len(releaseInfo.Assets))
	for _, a := range releaseInfo.Assets {
		if !isPlainFileName(a.Name) {
			logLine(messages.Text("logs.unsafe_remote_name", messages.Values{"Name": a.Name}))
			continue
		}
		assets = append(assets, a)
	}
	asset := findReleaseAsset(assets, aliases)
	if asset.BrowserDownloadURL == "" {
		logLine(messages.Text("logs.no_jgrpp_asset", messages.Values{"Tag": tagName, "OS": osType}))
		callbacks.failed(noBuildError(osType))
		return false
	}

	archivePath := filepath.Join(downloadDir, asset.Name)
	logLine(messages.Text("logs.downloading_tag", messages.Values{"Tag": tagName}))

	if err := os.MkdirAll(downloadDir, 0755); err != nil {
		logLine(messages.Text("logs.create_download_directory_failed", messages.Values{"Path": downloadDir, "Cause": err}))
		callbacks.failed(err)
		return false
	}

	// A digest in another algorithm keeps its prefix, so it is not mistaken for a SHA-256.
	checksum := strings.TrimPrefix(asset.Digest, "sha256:")
	if err := downloadAndExtractTo(ctx, downloadClient, asset.BrowserDownloadURL, archivePath, checksum, config, osType, logger, callbacks); err != nil {
		logLine(messages.Text("logs.install_failed", messages.Values{"Asset": asset.Name, "Cause": err}))
		callbacks.failed(err)
		return false
	}
	return true
}
