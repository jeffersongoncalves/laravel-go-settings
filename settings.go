// Package settings stores strongly typed settings in the database, for Laravel for Go.
//
// Inspired by spatie/laravel-settings and table-compatible with it: one row per property in
// settings(group, name, locked, payload), the payload being the JSON-encoded value. A PHP app
// and a Go app can share the table.
//
// A settings type is a plain struct with json tags and a Group method. [Get] starts from the
// defaults (the zero value, or the type's Defaults method) and overlays the stored rows, [Save]
// writes one row per field. Missing rows read as the default, so there is nothing to seed.
package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/jeffersongoncalves/laravel-go-settings/migrations"
)

// Settings is a group of settings: every json field is one settings row of Group().
//
// Optional methods, on the value receiver:
//
//	Defaults() T          // the values of properties without a row (default: the zero value)
//	Encrypted() []string  // json names stored encrypted, like spatie's encrypted()
type Settings interface {
	// Group is the group column, like spatie's Settings::group().
	Group() string
}

// Setting is one stored property. Locked properties keep their stored value on [Save].
type Setting struct {
	ID        int64                   `json:"id"`
	Group     string                  `json:"group"`
	Name      string                  `json:"name"`
	Locked    bool                    `json:"locked"`
	Payload   db.JSON[jsontext.Value] `json:"payload"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (Setting) TableName() string { return "settings" }

// Package registers the settings table migration.
type Package struct{}

// New returns the package: add it to laravel.Options.Packages.
func New() *Package { return &Package{} }

// Register adds the migration; it does nothing when a PHP app already created the table.
func (*Package) Register(app *laravel.Registrar) error {
	app.Migrations(migrations.All...)
	return nil
}

// Defaults returns the T values used for properties without a row.
func Defaults[T Settings]() T {
	var zero T
	if d, ok := any(zero).(interface{ Defaults() T }); ok {
		return d.Defaults()
	}
	return zero
}

// Get returns the T settings: [Defaults] overlaid with the stored rows of T's group.
// It fails when the query fails, a stored payload doesn't fit its field type or an encrypted
// one can't be decrypted.
func Get[T Settings](ctx context.Context) (T, error) {
	var out T
	fields, err := fieldsOf(Defaults[T]())
	if err != nil {
		return out, err
	}
	rows, err := rowsOf(ctx, out.Group())
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		value, err := decoded(ctx, out, row)
		if err != nil {
			return out, err
		}
		// PHP encodes an empty map as []: keep it when the field takes a list, else {}.
		if list, ok := value.([]any); ok && len(list) == 0 {
			probe, _ := json.Marshal(map[string]any{row.Name: list})
			if json.Unmarshal(probe, new(T)) != nil {
				value = map[string]any{}
			}
		}
		fields[row.Name] = value
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("settings: %s: %w", out.Group(), err)
	}
	return out, nil
}

// Save stores every field of value as a row of its group. Locked rows and unchanged values are
// left alone. It fails when a query or an encryption fails.
func Save[T Settings](ctx context.Context, value T) error {
	fields, err := fieldsOf(value)
	if err != nil {
		return err
	}
	rows, err := rowsOf(ctx, value.Group())
	if err != nil {
		return err
	}
	stored := map[string]*Setting{}
	for i := range rows {
		stored[rows[i].Name] = &rows[i]
	}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		field := fields[name]
		row := stored[name]
		if row != nil {
			if row.Locked {
				continue
			}
			if current, err := decoded(ctx, value, *row); err == nil && reflect.DeepEqual(current, field) {
				continue
			}
		}
		var payload any = field
		if encrypted(value, name) {
			text, err := crypt.EncryptString(ctx, phpSerialize(field))
			if err != nil {
				return err
			}
			payload = text
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		if row != nil {
			err = model.Update(ctx, row, db.Values{"payload": db.NewJSON(jsontext.Value(raw))})
		} else {
			err = model.Create(ctx, &Setting{Group: value.Group(), Name: name, Payload: db.NewJSON(jsontext.Value(raw))})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func rowsOf(ctx context.Context, group string) ([]Setting, error) {
	return model.Query[Setting]().WhereEq("group", group).Get(ctx)
}

func encrypted(s Settings, name string) bool {
	e, ok := s.(interface{ Encrypted() []string })
	return ok && slices.Contains(e.Encrypted(), name)
}

// fieldsOf returns the JSON fields of value.
func fieldsOf(value any) (map[string]any, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	fields, ok := decodeJSON(data).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("settings: %T must encode to a JSON object", value)
	}
	return fields, nil
}

// decodeJSON keeps numbers as json.Number, so integers stay exact and serialize as PHP ints.
func decodeJSON(data []byte) any {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil
	}
	return v
}

// decoded returns the row's value, decrypted when the property is encrypted.
func decoded(ctx context.Context, s Settings, row Setting) (any, error) {
	value := decodeJSON(row.Payload.V)
	text, ok := value.(string)
	if !ok || !encrypted(s, row.Name) {
		return value, nil
	}
	plain, err := crypt.DecryptString(ctx, text)
	if err != nil {
		return nil, fmt.Errorf("settings: %s.%s: %w", row.Group, row.Name, err)
	}
	if value, ok = phpUnserialize(plain); !ok {
		return nil, fmt.Errorf("settings: %s.%s: invalid encrypted value", row.Group, row.Name)
	}
	return value, nil
}
