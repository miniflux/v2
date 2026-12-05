# Translations

Each language has a JSON file in [`translations`](translations), embedded in the binary at build time. `en_US.json` is the reference: the unit tests fail if another file is missing one of its keys.

## Translation Files

A file maps keys to translated strings:

```json
{
    "menu.unread": "Non lus",
    "error.feed_invalid_scraper_rule": "La règle de récupération du contenu n'est pas un sélecteur CSS valide : %s.",
    "time_elapsed.minutes": [
        "il y a %d minute",
        "il y a %d minutes"
    ]
}
```

- Keys are IDs, so the same English text can be translated differently depending on context.
- Error messages (`error.*` keys) are shown in English in logs and API responses, and translated in the user interface.
- Placeholders such as `%s` and `%d` follow the [`fmt`](https://pkg.go.dev/fmt) syntax and must be kept.
- A list holds the plural forms of the language, in order.

## Plural Forms

[`plural.go`](plural.go) picks the plural form for a number. Languages without their own rule use the first form for 0 and 1 and the second form above 1. The [CLDR plural rules](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html) list the forms of each language.

## Update a Translation

Edit `translations/xx_XX.json` and send a pull request.

When you add a key, add it to every file, next to the same neighbor key, and translate it in each language. Translations by native speakers are best. When none is available, a machine translation is better than the English text.

## Add a Language

1. Copy `translations/en_US.json` to `translations/xx_XX.json` and translate the strings.
2. Add the language to `AvailableLanguages` in [`locale.go`](locale.go), with its name in that language, for example `"de_DE": "Deutsch"`.
3. Add its number of plural forms to `TestTranslationFilePluralForms` in [`catalog_test.go`](catalog_test.go). If `plural.go` has no rule for it yet, add one there and in `plural_test.go`.
4. Run `make test`. Then run `make run` to check the user interface, rebuilding after each change.

The pull request should only change these files.
