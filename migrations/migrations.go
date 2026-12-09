// Package migrations holds the settings table migration, same table as spatie/laravel-settings.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All is the settings migration; settings.New() registers it.
var All = []db.Migration{{Name: "2026_12_08_000000_create_settings_table", Run: createSettings}}

// createSettings is skipped when the table already exists (created by the PHP app).
func createSettings(ctx context.Context) error {
	exists, err := schema.HasTable(ctx, "settings")
	if err != nil || exists {
		return err
	}
	return schema.Create(ctx, "settings", func(t *schema.Blueprint) {
		t.ID()
		t.String("group")
		t.String("name")
		t.Boolean("locked").Default(false)
		t.JSON("payload")
		t.Timestamps()
		t.Unique("group", "name")
	})
}
