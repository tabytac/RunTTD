package messages

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"path"
	"slices"
	"strings"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	messageTemplate "github.com/nicksnyder/go-i18n/v2/i18n/template"
	"golang.org/x/text/language"
)

//go:embed catalog/*.json
var catalogs embed.FS

type Values map[string]any

var (
	bundle, catalogErrors = loadCatalogs(catalogs)
	english               = i18n.NewLocalizer(bundle, "en")
	current               = i18n.NewLocalizer(bundle, systemLocales()...)
)

func CatalogErrors() []error {
	return slices.Clone(catalogErrors)
}

func loadCatalogs(files fs.FS) (*i18n.Bundle, []error) {
	b := i18n.NewBundle(language.English)
	b.RegisterUnmarshalFunc("json", json.Unmarshal)
	paths, err := fs.Glob(files, "catalog/*.json")
	if err != nil {
		panic(err)
	}
	// Load English first so it wins ties with regional English catalogs.
	if _, err := b.LoadMessageFileFS(files, "catalog/en.json"); err != nil {
		panic(err)
	}
	var rejected []error
	for _, filename := range paths {
		if filename == "catalog/en.json" {
			continue
		}
		tag, err := language.Parse(strings.TrimSuffix(path.Base(filename), ".json"))
		if err == nil && tag == language.English {
			err = fmt.Errorf("the locale is already supplied by catalog/en.json")
		}
		if err == nil {
			_, err = b.LoadMessageFileFS(files, filename)
		}
		if err != nil {
			rejected = append(rejected, fmt.Errorf("skipping message catalog %q: %w", filename, err))
		}
	}
	return b, rejected
}

func Text(id string, values ...Values) string {
	return text(current, id, values)
}

// English formats text that needs a fixed language, such as generated profile names.
func English(id string, values ...Values) string {
	return text(english, id, values)
}

func text(localizer *i18n.Localizer, id string, values []Values) string {
	var data Values
	if len(values) > 0 {
		data = values[0]
	}
	return render(localizer, &i18n.LocalizeConfig{MessageID: id, TemplateData: data})
}

func Plural(id string, count int, values Values) string {
	return render(current, &i18n.LocalizeConfig{MessageID: id, PluralCount: count, TemplateData: values})
}

var parser = &messageTemplate.TextParser{Option: "missingkey=error"}

func render(localizer *i18n.Localizer, config *i18n.LocalizeConfig) string {
	config.TemplateParser = parser
	if text, err := localizer.Localize(config); err == nil && text != "" {
		return text
	}
	text, err := english.Localize(config)
	if err != nil {
		log.Print(err)
		return config.MessageID
	}
	return text
}

type wrappedError struct {
	text  string
	cause error
}

func (e wrappedError) Error() string { return e.text }
func (e wrappedError) Unwrap() error { return e.cause }

// Wrap renders an error message with a named Cause and preserves errors.Is and errors.As.
func Wrap(id string, cause error, values Values) error {
	data := Values{"Cause": cause}
	for name, value := range values {
		data[name] = value
	}
	return wrappedError{Text(id, data), cause}
}
