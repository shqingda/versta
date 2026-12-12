package view

import (
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/i18n"
)

var (
	localeOnce   sync.Once
	systemLocale string
	activeLocale atomic.Value // string
)

// setLanguage switches Go-side localized strings at runtime. Empty string
// restores the system locale detected at startup.
func setLanguage(lang string) {
	localeOnce.Do(func() {
		systemLocale = i18n.Locale()
		activeLocale.Store("")
		i18n.SetLocaleFunc(func() string {
			if v, ok := activeLocale.Load().(string); ok && v != "" {
				return v
			}
			return systemLocale
		})
	})
	activeLocale.Store(lang)
}
