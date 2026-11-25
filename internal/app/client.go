package app

import (
	"context"

	"runttd/internal/domain"
)

// Client is the registry contract for an engine track: its ID, display name,
// selectable versions and install lookup. LaunchProfile dispatches on client ID
// instead, since it needs track, logger and progress plumbing the interface lacks.
type Client interface {
	ID() string
	DisplayName() string
	FetchVersions(ctx context.Context, cfg *domain.Config) ([]string, error)
	FindInstalled(ctx context.Context, version string, cfg *domain.Config) (string, error)
}
