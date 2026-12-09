![Laravel Go Settings](banners/laravel-go-settings.png)

# Laravel Go Settings

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-settings?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-settings/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-settings/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-settings/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-settings?style=flat-square)](LICENSE.md)

Strongly typed settings stored in the database for [Laravel for Go](https://go.laravel.com). A settings group is a plain struct with json tags. Read it with `Get`, change it, store it with `Save`.

Inspired by [spatie/laravel-settings](https://github.com/spatie/laravel-settings) and **table-compatible with it**: same `settings` table, one row per property, the payload being the JSON-encoded value. A PHP app using spatie/laravel-settings and a Go app using this module can share the same database.

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## How it differs from spatie/laravel-settings

- **Defaults live in a `Defaults()` method (or the zero value), not in settings migrations.** A property without a row reads as its default, so there is nothing to seed. `Save` writes the rows.
- **No settings repositories or casts.** Field types are whatever `encoding/json` handles.
- **Locked properties** (`locked = true`) are read normally and left alone by `Save`, like in spatie. Lock or unlock them on the `Setting` model.
- **Errors instead of silent fallbacks**: `Get` and `Save` return an `error`.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-settings
```

```go
import settings "github.com/jeffersongoncalves/laravel-go-settings"

laravel.Options{
	Packages: []laravel.Package{settings.New()},
}
```

The package registers the `settings` table migration (`migrations.All`): it runs with `migrate`, and does nothing when a PHP app already created the table.

## Usage

```go
type GeneralSettings struct {
	SiteName   string `json:"site_name"`
	SiteActive bool   `json:"site_active"`
}

// Group is the spatie group, required.
func (GeneralSettings) Group() string { return "general" }

// Defaults is optional: without it, missing properties read as the zero value.
func (GeneralSettings) Defaults() GeneralSettings {
	return GeneralSettings{SiteName: "Laravel", SiteActive: true}
}

func show(r *web.Request) *web.Response {
	s, err := settings.Get[GeneralSettings](r) // defaults + stored rows
	if err != nil {
		return web.Fail(err)
	}
	s.SiteName = "Acme"
	if err := settings.Save(r, s); err != nil { // one row per field, upserted
		return web.Fail(err)
	}
	return web.JSON(s)
}
```

Every json field is one row named after its json name. Use value receivers. `settings.Defaults[T]()` returns the defaults.

`Setting` is the model behind the table (`group`, `name`, `locked`, `payload`), for admin screens or to lock a property:

```go
rows, err := model.Query[settings.Setting]().WhereEq("group", "general").Get(ctx)
```

### Encrypted properties

List their json names in `Encrypted()`, like spatie's `encrypted()`. They are stored as Laravel's `encrypt($value)` output (`APP_KEY`, PHP-serialized value), so a PHP app with the same `APP_KEY` reads them too, and the other way round.

```go
func (DiscordSettings) Encrypted() []string { return []string{"webhook_url"} }
```

PHP writes an empty array as `[]`: it reads as an empty map for map and struct fields.

## Errors

`Get` fails when the query fails, a stored payload doesn't fit its field type or an encrypted one can't be decrypted. `Save` fails when a query or an encryption fails.

## Testing

```bash
go test ./...
```

The tests use SQLite in memory with `laraveltest.RefreshDatabase`.

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
