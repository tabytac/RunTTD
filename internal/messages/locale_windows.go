package messages

import (
	"github.com/jeandeaual/go-locale"
	"golang.org/x/sys/windows"
)

func systemLocales() []string {
	preferred, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err == nil && len(preferred) > 0 {
		return preferred
	}
	fallback, _ := locale.GetLocales()
	return fallback
}
