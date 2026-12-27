package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/messages"
)

var (
	cdnVersionFolderRe = regexp.MustCompile(`href="(?:https?://[^"]*/)?([0-9][0-9A-Za-z.\-]*)/"`)
	cdnYearFolderRe    = regexp.MustCompile(`href="(?:https?://[^"]*/)?((?:19|20)\d{2})/"`)
	cdnNightlyBuildRe  = regexp.MustCompile(`href="(?:https?://[^"]*/)?([0-9]{8}-[^"]+)/"`)
)

// parseHrefFolders returns the distinct capture-group-1 values in first-seen order,
// skipping empty ones. clean transforms each capture and may be nil.
func parseHrefFolders(html string, re *regexp.Regexp, clean func(string) string) []string {
	set := map[string]bool{}
	out := []string{}
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		if len(m) < 2 {
			continue
		}
		tag := m[1]
		if clean != nil {
			tag = clean(tag)
		}
		if tag == "" || set[tag] {
			continue
		}
		set[tag] = true
		out = append(out, tag)
	}
	return out
}

// ParseCDNVersionFoldersFromHTML returns the version folder names in a CDN stable index page.
func ParseCDNVersionFoldersFromHTML(html string) []string {
	return parseHrefFolders(html, cdnVersionFolderRe, strings.TrimSpace)
}

// ParseCDNYearFoldersFromHTML returns the year folder names in the CDN root index page.
func ParseCDNYearFoldersFromHTML(html string) []string {
	return parseHrefFolders(html, cdnYearFolderRe, nil)
}

// ParseNightlyBuildFoldersFromHTML returns the dated nightly build folder names in a year index page.
func ParseNightlyBuildFoldersFromHTML(html string) []string {
	return parseHrefFolders(html, cdnNightlyBuildRe, func(s string) string {
		s = strings.TrimSpace(s)
		// The build name ends up in archive file names, so it must be one path element.
		if !isPlainFileName(s) {
			return ""
		}
		return s
	})
}

// ParseReleaseManifest returns the `- id:` entries of a CDN manifest and their
// checksums. Stable and nightly manifests share this shape.
func ParseReleaseManifest(text string) domain.NightlyManifestData {
	out := domain.NightlyManifestData{FileIDs: []string{}, SHA256: map[string]string{}}
	id := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "- id:") {
			id = strings.TrimSpace(strings.TrimPrefix(line, "- id:"))
			if id != "" {
				out.FileIDs = append(out.FileIDs, id)
			}
		} else if sum, ok := strings.CutPrefix(line, "sha256sum:"); ok && id != "" {
			out.SHA256[id] = strings.TrimSpace(sum)
		}
	}
	return out
}

// preferredExtsForOS lists acceptable archive extensions, most preferred first. Old
// folders need several, since Linux gained .tar.xz only at 1.4.0 and macOS used .dmg
// before .zip. Installers, symbols, packages, source and docs are left out on purpose.
func preferredExtsForOS(osType string) []string {
	switch {
	case strings.Contains(osType, "linux"):
		return []string{".tar.xz", ".tar.bz2", ".tar.gz", ".zip"}
	case strings.Contains(osType, "mac") || strings.Contains(osType, "darwin"):
		return []string{".dmg", ".zip"}
	default:
		return []string{".zip"}
	}
}

// selectManifestAsset returns the first id matching an alias and a preferred extension,
// with aliases as the outer loop so canonical wins. The index is the matched alias, or
// -1 if none; an index above 0 means a cross-arch fallback, which the caller logs.
func selectManifestAsset(ids, aliases, exts []string) (string, int) {
	for ai, alias := range aliases {
		alias = strings.ToLower(strings.TrimSpace(alias))
		if alias == "" {
			continue
		}
		for _, ext := range exts {
			for _, id := range ids {
				lower := strings.ToLower(id)
				if strings.Contains(lower, alias) && strings.HasSuffix(lower, ext) {
					return id, ai
				}
			}
		}
	}
	return "", -1
}

// osDisplayHint returns the OS name shown in skip messages.
func osDisplayHint(osType string) string {
	switch {
	case strings.Contains(osType, "linux"):
		return messages.Text("platform.linux")
	case strings.Contains(osType, "mac") || strings.Contains(osType, "darwin"):
		return messages.Text("platform.macos")
	default:
		return messages.Text("platform.windows")
	}
}

func noBuildError(osType string) error {
	return errors.New(messages.Text("download.reason_no_build", messages.Values{"OS": osDisplayHint(osType)}))
}

// FetchNightlyManifest fetches and parses manifest.yaml for a nightly build.
func FetchNightlyManifest(ctx context.Context, base, year, version string) (domain.NightlyManifestData, error) {
	url := fmt.Sprintf("%s/%s/%s/manifest.yaml", strings.TrimRight(base, "/"), year, version)
	return fetchCDNManifest(ctx, url,
		"cdn.nightly_manifest_fetch_failed", "cdn.nightly_manifest_http_error", "cdn.nightly_manifest_read_failed")
}

// FetchReleaseManifest fetches and parses manifest.yaml for a stable release. Unlike
// nightlies, the URL has no year segment, for example {base}/{version}/manifest.yaml.
func FetchReleaseManifest(ctx context.Context, base, version string) (domain.NightlyManifestData, error) {
	url := fmt.Sprintf("%s/%s/manifest.yaml", strings.TrimRight(base, "/"), version)
	return fetchCDNManifest(ctx, url,
		"cdn.release_manifest_fetch_failed", "cdn.release_manifest_http_error", "cdn.release_manifest_read_failed")
}

func fetchCDNManifest(ctx context.Context, url, fetchErrorID, statusErrorID, readErrorID string) (domain.NightlyManifestData, error) {
	resp, err := doGETWithRetry(ctx, httpClient, url)
	if err != nil {
		return domain.NightlyManifestData{}, messages.Wrap(fetchErrorID, err, nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return domain.NightlyManifestData{}, errors.New(messages.Text(statusErrorID, messages.Values{"Status": resp.StatusCode}))
	}
	body, err := readMetadataBody(resp.Body)
	if err != nil {
		return domain.NightlyManifestData{}, messages.Wrap(readErrorID, err, nil)
	}
	return ParseReleaseManifest(string(body)), nil
}

// FetchRecentNightlyVersions returns up to limit nightly build folders, newest first,
// scraping the year folders from the newest down.
func FetchRecentNightlyVersions(ctx context.Context, base string, limit int) ([]string, error) {
	if limit <= 0 {
		return []string{}, nil
	}
	baseTrimmed := strings.TrimRight(base, "/")

	resp, err := doGETWithRetry(ctx, httpClient, baseTrimmed+"/")
	if err != nil {
		return nil, messages.Wrap("cdn.nightly_index_fetch_failed", err, nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New(messages.Text("cdn.nightly_index_http_error", messages.Values{"Status": resp.StatusCode}))
	}
	body, err := readMetadataBody(resp.Body)
	if err != nil {
		return nil, messages.Wrap("cdn.nightly_index_read_failed", err, nil)
	}

	years := ParseCDNYearFoldersFromHTML(string(body))
	if len(years) == 0 {
		return []string{}, nil
	}
	sort.Sort(sort.Reverse(sort.StringSlice(years)))

	all := []string{}
	seen := map[string]bool{}
	for _, year := range years {
		yearURL := fmt.Sprintf("%s/%s/", baseTrimmed, year)
		yResp, err := doGETWithRetry(ctx, httpClient, yearURL)
		if err != nil {
			continue
		}
		if yResp.StatusCode != 200 {
			yResp.Body.Close()
			continue
		}
		yBody, err := readMetadataBody(yResp.Body)
		yResp.Body.Close()
		if err != nil {
			continue
		}
		builds := ParseNightlyBuildFoldersFromHTML(string(yBody))
		sort.Sort(sort.Reverse(sort.StringSlice(builds)))
		for _, b := range builds {
			if !seen[b] {
				seen[b] = true
				all = append(all, b)
				if len(all) >= limit {
					return all, nil
				}
			}
		}
	}

	return all, nil
}

// FetchAvailableVersionsForClient lists the downloadable versions of client, from
// GitHub for jgrpp and from the CDN for vanilla.
func FetchAvailableVersionsForClient(ctx context.Context, client string, cfg *domain.Config) ([]string, error) {
	switch client {
	case "jgrpp":
		return FetchAvailableVersions(ctx, cfg)
	case "vanilla", "vanilla-nightly":
		if client == "vanilla-nightly" {
			base := cfg.NightlyMirror
			if base == "" {
				base = domain.DefaultNightlyMirror
			}
			return FetchRecentNightlyVersions(ctx, base, 10)
		}

		base := cfg.VanillaMirror
		if base == "" {
			base = domain.DefaultVanillaMirror
		}
		resp, err := doGETWithRetry(ctx, httpClient, base)
		if err != nil {
			return nil, messages.Wrap("cdn.vanilla_index_fetch_failed", err, nil)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, errors.New(messages.Text("cdn.vanilla_index_http_error", messages.Values{"Status": resp.StatusCode}))
		}
		body, err := readMetadataBody(resp.Body)
		if err != nil {
			return nil, messages.Wrap("cdn.vanilla_index_read_failed", err, nil)
		}
		return ParseCDNVersionFoldersFromHTML(string(body)), nil
	default:
		return nil, errors.New(messages.Text("cdn.unknown_client", messages.Values{"Client": client}))
	}
}

// CheckForNewVersionForClientTrack returns the newest version tag for client on track,
// or "" on failure. A jgrpp failure reason goes to logger, which may be nil.
func CheckForNewVersionForClientTrack(ctx context.Context, client string, cfg *domain.Config, track string, logger *Logger) string {
	switch client {
	case "jgrpp":
		// /releases/latest excludes pre-releases, so jgrpp ignores track and stays on stable.
		return CheckForNewVersion(ctx, cfg, logger)
	case "vanilla", "vanilla-nightly":
		versions, err := FetchAvailableVersionsForClient(ctx, client, cfg)
		if err != nil || len(versions) == 0 {
			return ""
		}
		for _, v := range versions {
			vv := strings.TrimSpace(v)
			if vv == "" {
				continue
			}
			if track == "stable" && IsPreReleaseVersion(strings.ToLower(vv)) {
				continue
			}
			return vv
		}
		return ""
	default:
		return ""
	}
}

// DownloadAndExtractVersionForClientWithLogger installs version of client into its
// download directory, logging progress and failures. It reports whether it succeeded.
func DownloadAndExtractVersionForClientWithLogger(ctx context.Context, version, client string, cfg *domain.Config, logger *Logger, callbacks *DownloadCallbacks) bool {
	logLine := func(line string) {
		if logger != nil {
			logger.Append(line)
		}
	}
	if client == "jgrpp" {
		return DownloadAndExtractVersionWithLogger(ctx, version, cfg, logger, callbacks)
	}

	base := cfg.VanillaMirror
	if client == "vanilla-nightly" {
		base = cfg.NightlyMirror
		if base == "" {
			base = domain.DefaultNightlyMirror
		}
	}
	if base == "" {
		base = domain.DefaultVanillaMirror
	}

	// Each guessed name keeps the OS tag of the alias it was built from, so a win32
	// fallback is not filed under the configured architecture.
	type candidate struct{ name, osTag string }
	platformAliases := ClientPlatformAliases(cfg)
	candidates := []candidate{}
	for _, plat := range platformAliases {
		tag := canonicalOSTag(plat)
		candidates = append(candidates,
			candidate{fmt.Sprintf("openttd-%s-%s.zip", version, plat), tag},
			candidate{fmt.Sprintf("openttd-%s-%s.tar.xz", version, plat), tag},
			candidate{fmt.Sprintf("openttd-%s-%s.dmg", version, plat), tag},
		)
	}
	configuredTag := resolveOSType(cfg)
	candidates = append(candidates,
		candidate{fmt.Sprintf("openttd-%s.zip", version), configuredTag},
		candidate{fmt.Sprintf("openttd-%s.tar.xz", version), configuredTag},
		candidate{fmt.Sprintf("openttd-%s.dmg", version), configuredTag},
	)

	downloadDir := ClientDownloadDir(cfg, client)
	if err := os.MkdirAll(downloadDir, 0755); err != nil {
		logLine(messages.Text("logs.create_download_folder_failed", messages.Values{"Path": downloadDir, "Cause": err}))
		callbacks.failed(err)
		return false
	}

	installFromManifest := func(manifest domain.NightlyManifestData, buildURL, noBuildID, selectedID, downloadErrorID string) bool {
		osType := resolveOSType(cfg)
		plainIDs := make([]string, 0, len(manifest.FileIDs))
		for _, id := range manifest.FileIDs {
			if !isPlainFileName(id) {
				logLine(messages.Text("logs.unsafe_remote_name", messages.Values{"Name": id}))
				continue
			}
			plainIDs = append(plainIDs, id)
		}
		id, aliasIdx := selectManifestAsset(plainIDs, platformAliases, preferredExtsForOS(osType))
		if id == "" {
			logLine(messages.Text(noBuildID, messages.Values{"OS": osDisplayHint(osType), "Version": version}))
			callbacks.failed(noBuildError(osType))
			return false
		}
		if aliasIdx > 0 {
			logLine(messages.Text("logs.build_emulation", messages.Values{"OS": osType, "Version": version, "Asset": platformAliases[aliasIdx]}))
		}
		matchedTag := canonicalOSTag(platformAliases[aliasIdx])
		url := buildURL + "/" + id
		logLine(messages.Text(selectedID, messages.Values{"URL": url}))
		archivePath := filepath.Join(downloadDir, id)
		if err := downloadAndExtractTo(ctx, downloadClient, url, archivePath, manifest.SHA256[id], cfg, matchedTag, logger, callbacks); err != nil {
			logLine(messages.Text(downloadErrorID, messages.Values{"URL": url, "Cause": err}))
			callbacks.failed(err)
			return false
		}
		return true
	}

	baseTrimmed := strings.TrimRight(base, "/")
	nightlyYear := ""
	if client == "vanilla-nightly" {
		if len(version) >= 4 {
			nightlyYear = version[:4]
		}
	}
	// A fetched manifest is authoritative. With no server to answer, every guessed URL
	// below would only repeat the same failure and its retries.
	if client == "vanilla-nightly" && nightlyYear != "" {
		manifest, err := FetchNightlyManifest(ctx, baseTrimmed, nightlyYear, version)
		if err != nil {
			logLine(messages.Text("logs.nightly_manifest_failed", messages.Values{"Cause": err}))
			if isConnectionFailure(err) {
				callbacks.failed(err)
				return false
			}
		} else {
			return installFromManifest(manifest, baseTrimmed+"/"+nightlyYear+"/"+version,
				"logs.no_nightly_build", "logs.selected_nightly_asset", "logs.nightly_asset_failed")
		}
	}

	if client == "vanilla" {
		manifest, err := FetchReleaseManifest(ctx, baseTrimmed, version)
		if err != nil {
			logLine(messages.Text("logs.release_manifest_failed", messages.Values{"Version": version, "Cause": err}))
			if isConnectionFailure(err) {
				callbacks.failed(err)
				return false
			}
		} else {
			return installFromManifest(manifest, baseTrimmed+"/"+version,
				"logs.no_release_build", "logs.selected_asset", "logs.asset_download_failed")
		}
	}

	var lastErr error = httpStatusError(http.StatusNotFound)
	for _, c := range candidates {
		name := c.name
		if !isPlainFileName(name) {
			logLine(messages.Text("logs.unsafe_remote_name", messages.Values{"Name": name}))
			continue
		}
		urlCandidates := []string{}
		if nightlyYear != "" {
			urlCandidates = append(urlCandidates, baseTrimmed+"/"+nightlyYear+"/"+version+"/"+name)
		}
		urlCandidates = append(urlCandidates, baseTrimmed+"/"+version+"/"+name, baseTrimmed+"/"+name)
		for _, url := range urlCandidates {
			archivePath := filepath.Join(downloadDir, name)
			if err := downloadAndExtractTo(ctx, downloadClient, url, archivePath, "", cfg, c.osTag, logger, callbacks); err != nil {
				if ctx.Err() != nil {
					return false
				}
				if errors.Is(err, httpStatusError(http.StatusNotFound)) {
					continue // a wrong guess says nothing about why a right one failed
				}
				lastErr = err
				logLine(messages.Text("logs.asset_download_failed", messages.Values{"URL": url, "Cause": err}))
				// A full disk or a folder that can't be written fails every guess alike.
				var pathErr *os.PathError
				var linkErr *os.LinkError
				if isDiskFull(err) || errors.As(err, &pathErr) || errors.As(err, &linkErr) {
					callbacks.failed(err)
					return false
				}
				continue
			}
			return true
		}
	}

	callbacks.failed(lastErr)
	return false
}
