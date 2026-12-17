// Package version computes the next version of a provider from its tags.
package version

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

var pattern = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-nightly\.(\d+))?$`)

// Version is a release version. Nightly is 0 for a stable version, and nightly
// versions start at 1.
type Version struct {
	Major, Minor, Patch, Nightly int
}

// Parse reads a tag. It reports false for a tag that isn't a release of this
// scheme, such as a release candidate.
func Parse(tag string) (Version, bool) {
	m := pattern.FindStringSubmatch(tag)
	if m == nil {
		return Version{}, false
	}
	n := make([]int, 4)
	for i, s := range m[1:] {
		if s == "" {
			continue
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			return Version{}, false
		}
		n[i] = v
	}
	if m[4] != "" && n[3] == 0 {
		return Version{}, false
	}
	return Version{Major: n[0], Minor: n[1], Patch: n[2], Nightly: n[3]}, true
}

func (v Version) String() string {
	s := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Nightly > 0 {
		s += fmt.Sprintf("-nightly.%d", v.Nightly)
	}
	return s
}

// Stable reports whether v is not a nightly.
func (v Version) Stable() bool { return v.Nightly == 0 }

// IsNightly reports whether a tag is a nightly.
func IsNightly(tag string) bool {
	v, ok := Parse(tag)
	return ok && !v.Stable()
}

// Compare orders versions. A nightly sorts below the stable version it precedes.
func Compare(a, b Version) int {
	if c := cmp.Or(cmp.Compare(a.Major, b.Major), cmp.Compare(a.Minor, b.Minor), cmp.Compare(a.Patch, b.Patch)); c != 0 {
		return c
	}
	if a.Stable() != b.Stable() {
		if a.Stable() {
			return 1
		}
		return -1
	}
	return cmp.Compare(a.Nightly, b.Nightly)
}

// History is the set of versions that a repository has tags for.
type History []Version

// LatestStable returns the highest stable version.
func (h History) LatestStable() (Version, bool) {
	return h.latest(Version.Stable)
}

// LatestMinor returns the release that started the latest stable minor version,
// such as v0.2.0 if v0.2.3 is the latest stable version.
func (h History) LatestMinor() (Version, bool) {
	stable, ok := h.LatestStable()
	first := stable
	for _, v := range h {
		if v.Stable() && v.Major == stable.Major && v.Minor == stable.Minor && Compare(v, first) < 0 {
			first = v
		}
	}
	return first, ok
}

// PreviousMinor returns the release that started the minor version before the
// latest one.
func (h History) PreviousMinor() (Version, bool) {
	latest, ok := h.LatestMinor()
	if !ok {
		return Version{}, false
	}
	return h.Before(latest).LatestMinor()
}

// LatestNightly returns the highest nightly of the next minor version.
func (h History) LatestNightly() (Version, bool) {
	next := h.NextMinor()
	return h.latest(func(v Version) bool {
		return !v.Stable() && v.Major == next.Major && v.Minor == next.Minor && v.Patch == 0
	})
}

// Before returns the versions below v.
func (h History) Before(v Version) History {
	return slices.DeleteFunc(slices.Clone(h), func(o Version) bool { return Compare(o, v) >= 0 })
}

func (h History) latest(keep func(Version) bool) (Version, bool) {
	var kept []Version
	for _, v := range h {
		if keep(v) {
			kept = append(kept, v)
		}
	}
	if len(kept) == 0 {
		return Version{}, false
	}
	return slices.MaxFunc(kept, Compare), true
}

// NextMinor is the minor release after the latest stable version.
func (h History) NextMinor() Version {
	stable, ok := h.LatestStable()
	if !ok {
		return Version{Minor: 1}
	}
	return Version{Major: stable.Major, Minor: stable.Minor + 1}
}

// NextNightly is the next nightly of the next minor release.
func (h History) NextNightly() Version {
	next := h.NextMinor()
	if last, ok := h.LatestNightly(); ok {
		next.Nightly = last.Nightly
	}
	next.Nightly++
	return next
}
