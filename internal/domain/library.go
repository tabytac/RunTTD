package domain

import "time"

// InstalledVersion describes one client/version folder found on disk.
type InstalledVersion struct {
	Path      string
	Client    string // "jgrpp" | "vanilla" | "vanilla-nightly" | "" if unclassifiable
	Version   string // inferred from the folder name for display and offline selection
	OSTag     string // raw OS and arch tag, such as "windows-win64"
	SizeBytes int64
	ModTime   time.Time
}

// LibraryEntry is an InstalledVersion annotated with the profiles that resolve
// to it; an empty ReferencedBy means an orphan no profile launches.
type LibraryEntry struct {
	InstalledVersion
	ReferencedBy []string
}
