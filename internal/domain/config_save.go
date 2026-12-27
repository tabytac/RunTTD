package domain

import (
	"errors"
	"os"
	"slices"
	"time"

	"runttd/internal/messages"
)

// SaveChanges locks the read, merge and atomic replacement where supported.
// The sidecar stays in place. Only the open handle owns the lock.
func SaveChanges(path string, base, local *Config) (*Config, []int, error) {
	return saveChanges(path, base, local, tryConfigLock)
}

func saveChanges(path string, base, local *Config, tryLock func(string) (*os.File, error)) (*Config, []int, error) {
	deadline := time.Now().Add(2 * time.Second)
	for {
		lock, err := tryLock(path + ".lock")
		if errors.Is(err, errors.ErrUnsupported) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if lock != nil {
			defer lock.Close()
			break
		}
		if time.Now().After(deadline) {
			return nil, nil, errors.New(messages.Text("config.busy"))
		}
		time.Sleep(10 * time.Millisecond)
	}
	disk, err := LoadConfig(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	var merged *Config
	var positions []int
	if disk == nil {
		snapshot := *local
		snapshot.Profiles = slices.Clone(local.Profiles)
		merged = &snapshot
		positions = make([]int, len(local.Profiles))
		for i := range positions {
			positions[i] = i
		}
	} else {
		merged, positions = MergeConfig(base, local, disk)
	}
	if err := SaveConfig(path, merged); err != nil {
		return nil, nil, err
	}
	return merged, positions, nil
}
