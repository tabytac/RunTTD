package domain

// ReleaseAsset is one downloadable file attached to a GitHub release.
type ReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"` // algorithm and hex value, as in "sha256:4e5f..."
}

// ReleaseInfo holds the GitHub release fields RunTTD reads.
type ReleaseInfo struct {
	TagName string         `json:"tag_name"`
	HTMLURL string         `json:"html_url"`
	Assets  []ReleaseAsset `json:"assets"`
}

// NightlyManifestData holds the file IDs listed in a CDN manifest, and the published
// SHA-256 of each ID that has one, unvalidated.
type NightlyManifestData struct {
	FileIDs []string
	SHA256  map[string]string
}
