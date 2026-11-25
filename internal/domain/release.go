package domain

// ReleaseAsset is one downloadable file attached to a GitHub release.
type ReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// ReleaseInfo holds the GitHub release fields RunTTD reads.
type ReleaseInfo struct {
	TagName string         `json:"tag_name"`
	HTMLURL string         `json:"html_url"`
	Assets  []ReleaseAsset `json:"assets"`
}

// NightlyManifestData holds the file IDs listed in a CDN manifest.
type NightlyManifestData struct {
	FileIDs []string
}
