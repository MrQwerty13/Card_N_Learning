package domain

import "fmt"

// Language is a supported language code.
type Language string

const (
	LangEN Language = "en"
	LangFR Language = "fr"
	LangDE Language = "de"
	LangRU Language = "ru" // native language of the UI and translations
)

// ValidStudy reports whether the language can be a deck's learning language.
func (l Language) ValidStudy() bool {
	switch l {
	case LangEN, LangFR, LangDE:
		return true
	}
	return false
}

// Valid reports whether the language code is known at all.
func (l Language) Valid() bool {
	return l.ValidStudy() || l == LangRU
}

// ParseLanguage validates a language code coming from the outside world.
func ParseLanguage(s string) (Language, error) {
	l := Language(s)
	if !l.Valid() {
		return "", fmt.Errorf("%w: unknown language %q", ErrValidation, s)
	}
	return l, nil
}
