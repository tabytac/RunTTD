package app

import (
	"context"
	"errors"
	"sync"

	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

var (
	registryMu     sync.RWMutex
	clientRegistry = map[string]Client{}

	// ErrUnknownClient is returned when a client ID has not been registered.
	ErrUnknownClient = errors.New(messages.Text("client.unknown_id"))
)

// RegisterClient adds c to the registry under c.ID(). It is safe for concurrent use.
func RegisterClient(c Client) {
	registryMu.Lock()
	defer registryMu.Unlock()
	clientRegistry[c.ID()] = c
}

// RegisterBuiltInClients registers the JGRPP, vanilla, vanilla nightly and custom clients.
func RegisterBuiltInClients() {
	RegisterClient(&jgrppClient{})
	RegisterClient(&vanillaClient{isNightly: false})
	RegisterClient(&vanillaClient{isNightly: true})
	RegisterClient(&customClient{})
}

// GetClient returns the Client registered under id, or nil.
func GetClient(id string) Client {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return clientRegistry[id]
}

// ClientDisplayName returns the registered display name for a client ID, or ""
// when the ID is unknown, so UI callers choose their own fallback label.
func ClientDisplayName(id string) string {
	if c := GetClient(id); c != nil {
		return c.DisplayName()
	}
	return ""
}

// launchClientName is what launch messages call a client whose version follows.
func launchClientName(id string) string {
	switch id {
	case "jgrpp":
		return messages.Text("client.jgrpp")
	case "vanilla":
		return messages.Text("client.openttd_short")
	case "vanilla-nightly":
		return messages.Text("client.nightly_short")
	}
	return id
}

// IsKnownClient reports whether clientID is registered. Empty defaults to jgrpp.
func IsKnownClient(clientID string) bool {
	if clientID == "" {
		clientID = "jgrpp"
	}
	return GetClient(clientID) != nil
}

// jgrppClient wraps platform GitHub releases helpers
type jgrppClient struct{}

func (j *jgrppClient) ID() string          { return "jgrpp" }
func (j *jgrppClient) DisplayName() string { return messages.Text("client.jgrpp_short") }
func (j *jgrppClient) FetchVersions(ctx context.Context, cfg *domain.Config) ([]string, error) {
	return platform.FetchAvailableVersions(ctx, cfg)
}
func (j *jgrppClient) FindInstalled(ctx context.Context, version string, cfg *domain.Config) (string, error) {
	folder := platform.FindVersionFolderClient(platform.ClientDownloadDir(cfg, "jgrpp"), version, "jgrpp", cfg)
	return folder, nil
}

// customClient covers user-managed executables. Version listing and lookup are
// no-ops, since the profile carries the folder directly.
type customClient struct{}

func (c *customClient) ID() string          { return "custom" }
func (c *customClient) DisplayName() string { return messages.Text("client.custom") }
func (c *customClient) FetchVersions(ctx context.Context, cfg *domain.Config) ([]string, error) {
	return nil, nil
}
func (c *customClient) FindInstalled(ctx context.Context, version string, cfg *domain.Config) (string, error) {
	return "", nil
}

// vanillaClient uses CDN mirrors
type vanillaClient struct{ isNightly bool }

func (v *vanillaClient) ID() string {
	if v.isNightly {
		return "vanilla-nightly"
	}
	return "vanilla"
}
func (v *vanillaClient) DisplayName() string {
	if v.isNightly {
		return messages.Text("client.vanilla_nightly")
	}
	return messages.Text("client.vanilla")
}
func (v *vanillaClient) FetchVersions(ctx context.Context, cfg *domain.Config) ([]string, error) {
	return platform.FetchAvailableVersionsForClient(ctx, v.ID(), cfg)
}
func (v *vanillaClient) FindInstalled(ctx context.Context, version string, cfg *domain.Config) (string, error) {
	folder := platform.FindVersionFolderClient(platform.ClientDownloadDir(cfg, v.ID()), version, v.ID(), cfg)
	return folder, nil
}

// withClient runs fn on the client registered as clientID, or returns ErrUnknownClient.
func withClient[T any](clientID string, fn func(Client) (T, error)) (T, error) {
	if c := GetClient(clientID); c != nil {
		return fn(c)
	}
	var zero T
	return zero, messages.Wrap("client.unknown", ErrUnknownClient, messages.Values{"ID": clientID})
}

func ClientFetchVersions(ctx context.Context, clientID string, cfg *domain.Config) ([]string, error) {
	return withClient(clientID, func(c Client) ([]string, error) { return c.FetchVersions(ctx, cfg) })
}

func ClientFindInstalled(ctx context.Context, clientID, version string, cfg *domain.Config) (string, error) {
	return withClient(clientID, func(c Client) (string, error) { return c.FindInstalled(ctx, version, cfg) })
}
