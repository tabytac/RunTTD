//go:build !windows

package messages

import "github.com/jeandeaual/go-locale"

func systemLocales() []string {
	locales, _ := locale.GetLocales()
	return locales
}
