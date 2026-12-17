package issue

import (
	"regexp"
	"slices"
	"strings"
)

// Maintainers are the logins of the people who decide for a repository.
type Maintainers []string

var (
	person = regexp.MustCompile(`^@[A-Za-z0-9][A-Za-z0-9-]*$`)
	link   = regexp.MustCompile(`\]\(https://github\.com/([A-Za-z0-9-]+)\)`)
)

// ParseMaintainers reads the people from CODEOWNERS and OWNERS.md. Teams don't
// count: their members aren't public.
func ParseMaintainers(codeowners, owners string) Maintainers {
	var m Maintainers
	add := func(login string) {
		if !m.Has(login) {
			m = append(m, login)
		}
	}
	for line := range strings.Lines(codeowners) {
		line, _, _ = strings.Cut(line, "#")
		for i, field := range strings.Fields(line) {
			if i > 0 && person.MatchString(field) {
				add(field[1:])
			}
		}
	}
	for _, match := range link.FindAllStringSubmatch(owners, -1) {
		add(match[1])
	}
	return m
}

// Has reports whether a login belongs to a maintainer.
func (m Maintainers) Has(login string) bool {
	return login != "" && slices.ContainsFunc(m, func(o string) bool { return strings.EqualFold(o, login) })
}
