package domain

import (
	"slices"
	"strings"

	"runttd/internal/messages"
)

// MergeConfig applies local changes since base to disk. The second result maps
// each local profile to its new position, or -1 if it disappeared.
func MergeConfig(base, local, disk *Config) (*Config, []int) {
	out := *disk
	out.FirstRun = local.FirstRun
	out.ParentDir = mergeValue(base.ParentDir, local.ParentDir, disk.ParentDir)
	out.DocsBasePath = mergeValue(base.DocsBasePath, local.DocsBasePath, disk.DocsBasePath)
	// A hand-edited blank would send downloads to the working directory.
	if strings.TrimSpace(out.ParentDir) == "" {
		out.ParentDir = local.ParentDir
	}
	if strings.TrimSpace(out.DocsBasePath) == "" {
		out.DocsBasePath = local.DocsBasePath
	}
	out.JgrppApiUrl = mergeValue(base.JgrppApiUrl, local.JgrppApiUrl, disk.JgrppApiUrl)
	out.OSType = mergeValue(base.OSType, local.OSType, disk.OSType)
	out.AutoOpenLog = mergeValue(base.AutoOpenLog, local.AutoOpenLog, disk.AutoOpenLog)
	out.AutoCloseOnStart = mergeValue(base.AutoCloseOnStart, local.AutoCloseOnStart, disk.AutoCloseOnStart)
	out.Verbose = mergeValue(base.Verbose, local.Verbose, disk.Verbose)
	out.LogToFile = mergeValue(base.LogToFile, local.LogToFile, disk.LogToFile)
	out.SubfolderPerClient = mergeValue(base.SubfolderPerClient, local.SubfolderPerClient, disk.SubfolderPerClient)
	out.ThemeVariant = mergeValue(base.ThemeVariant, local.ThemeVariant, disk.ThemeVariant)
	out.AccentPreset = mergeValue(base.AccentPreset, local.AccentPreset, disk.AccentPreset)
	out.DefaultClient = mergeValue(base.DefaultClient, local.DefaultClient, disk.DefaultClient)
	out.VanillaMirror = mergeValue(base.VanillaMirror, local.VanillaMirror, disk.VanillaMirror)
	out.NightlyMirror = mergeValue(base.NightlyMirror, local.NightlyMirror, disk.NightlyMirror)
	out.WindowWidth = mergeValue(base.WindowWidth, local.WindowWidth, disk.WindowWidth)
	out.WindowHeight = mergeValue(base.WindowHeight, local.WindowHeight, disk.WindowHeight)

	localKeys := profileKeys(base.Profiles, local.Profiles, disk.Profiles, len(base.Profiles), true)
	diskKeys := profileKeys(base.Profiles, disk.Profiles, local.Profiles, len(base.Profiles)+len(localKeys), false)
	profiles := make(map[int]Profile)
	for i, k := range diskKeys {
		profiles[k] = disk.Profiles[i]
	}
	for i, k := range localKeys {
		if k < len(base.Profiles) && local.Profiles[i] == base.Profiles[k] {
			continue
		}
		if k < len(base.Profiles) && nameReused(base.Profiles, disk.Profiles, diskKeys, k) {
			k = len(base.Profiles) + len(localKeys) + len(diskKeys) + i
			localKeys[i] = k
		}
		profiles[k] = local.Profiles[i]
	}
	for k, p := range base.Profiles {
		if !slices.Contains(localKeys, k) && profiles[k] == p {
			delete(profiles, k)
		}
	}

	// Two windows can each delete the other's last remaining profile.
	if len(profiles) == 0 && len(diskKeys) > 0 {
		last := len(diskKeys) - 1
		profiles[diskKeys[last]] = disk.Profiles[last]
	}

	// A rename or deletion can change either name without the user choosing another profile.
	follow := func(baseName, localName, diskName string) int {
		if localName != baseName {
			old := namedKey(base.Profiles, baseName, nil)
			changed := namedKey(local.Profiles, localName, localKeys)
			if old < 0 || (changed != old && (changed >= 0 || slices.Contains(localKeys, old))) {
				return changed
			}
		}
		return namedKey(disk.Profiles, diskName, diskKeys)
	}
	startup := follow(base.AutoLaunchProfile, local.AutoLaunchProfile, disk.AutoLaunchProfile)
	last := follow(base.LastProfile, local.LastProfile, disk.LastProfile)
	order := mergeOrder(localKeys, diskKeys, len(base.Profiles))
	out.Profiles = nil
	positions := make(map[int]int)
	for _, k := range order {
		p, keep := profiles[k]
		if !keep {
			continue
		}
		positions[k] = len(out.Profiles)
		out.Profiles = append(out.Profiles, p)
	}
	// Keep the name already on disk when independent additions collide.
	for i, k := range localKeys {
		pos, ok := positions[k]
		if !ok {
			localKeys[i] = -1
			continue
		}
		localKeys[i] = pos
		p := &out.Profiles[pos]
		if k < len(base.Profiles) && base.Profiles[k] == local.Profiles[i] {
			continue
		}
		for j, other := range out.Profiles {
			if j != pos && sameName(p.Name, other.Name) {
				p.Name = CopyName(out.Profiles, p.Name)
				break
			}
		}
	}
	out.AutoLaunchProfile = ""
	if pos, ok := positions[startup]; ok {
		out.AutoLaunchProfile = out.Profiles[pos].Name
	}
	out.LastProfile = ""
	if pos, ok := positions[last]; ok {
		out.LastProfile = out.Profiles[pos].Name
	}
	return &out, localKeys
}

func mergeValue[T comparable](base, local, disk T) T {
	if local != base {
		return local
	}
	return disk
}

func namedKey(profiles []Profile, name string, keys []int) int {
	if name != "" {
		for i, p := range profiles {
			if p.Name == name {
				if keys == nil {
					return i
				}
				return keys[i]
			}
		}
	}
	return -1
}

func sameName(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }

// nameReused reports whether disk renamed base profile k and gave its old name
// to a different one, which an edit of k must not overwrite.
func nameReused(base, disk []Profile, diskKeys []int, k int) bool {
	renamed, replaced := false, false
	for i, p := range disk {
		b := base[k]
		if diskKeys[i] == k {
			replaced = sameName(p.Name, b.Name) && p != b
			continue
		}
		b.Name = p.Name
		renamed = renamed || diskKeys[i] >= len(base) && p == b
	}
	return renamed && replaced
}

// A replacement in place can be a deletion followed by an unrelated addition.
// Guessing a rename in that case could overwrite the other window's edit, so
// only this window's own rows, saved one change at a time, get sameSlot.
func profileKeys(base, profiles, other []Profile, firstNew int, own bool) []int {
	keys := make([]int, len(profiles))
	used := make([]bool, len(base))
	for i, p := range profiles {
		keys[i] = firstNew + i
		for j, b := range base {
			if !used[j] && sameName(p.Name, b.Name) {
				keys[i] = j
				used[j] = true
				break
			}
		}
	}
	for i, p := range profiles {
		if keys[i] < firstNew {
			continue
		}
		match := -1
		for j, b := range base {
			if used[j] {
				continue
			}
			sameSlot := own && len(base) == len(profiles) && i == j && slices.Contains(other, b)
			if slices.ContainsFunc(other, func(o Profile) bool { return sameName(o.Name, b.Name) && o != b }) {
				continue
			}
			b.Name = p.Name
			if b == p || sameSlot {
				if match >= 0 {
					match = -1
					break
				}
				match = j
			}
		}
		if match >= 0 {
			keys[i] = match
			used[match] = true
		}
	}
	return keys
}

// Reorder only the span this window moved, leaving independent moves and
// new rows on disk in place. Undo goes before its next surviving neighbour.
func mergeOrder(local, disk []int, baseLen int) []int {
	order := slices.Clone(disk)
	var common []int
	for _, k := range local {
		if k < baseLen && slices.Contains(disk, k) {
			common = append(common, k)
		}
	}
	if !slices.IsSorted(common) {
		sorted := slices.Sorted(slices.Values(common))
		first, last := 0, len(common)-1
		for common[first] == sorted[first] {
			first++
		}
		for common[last] == sorted[last] {
			last--
		}
		moved := common[first : last+1]
		next := 0
		for i, k := range order {
			if slices.Contains(moved, k) {
				order[i] = moved[next]
				next++
			}
		}
	}
	at := len(order)
	for _, k := range slices.Backward(local) {
		if i := slices.Index(order, k); i >= 0 {
			at = i
		} else {
			order = slices.Insert(order, at, k)
		}
	}
	return order
}

// CopyName returns the first free copy name, ignoring case.
func CopyName(profiles []Profile, base string) string {
	candidate := messages.English("profile.copy_name", messages.Values{"Name": base})
	for n := 2; slices.ContainsFunc(profiles, func(p Profile) bool { return sameName(p.Name, candidate) }); n++ {
		candidate = messages.English("profile.copy_numbered_name", messages.Values{"Name": base, "Number": n})
	}
	return candidate
}
