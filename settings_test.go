package settings_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"reflect"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	settings "github.com/jeffersongoncalves/laravel-go-settings"
)

type GeneralSettings struct {
	SiteName   string  `json:"site_name"`
	SiteActive bool    `json:"site_active"`
	TrackingID *string `json:"tracking_id"`
}

func (GeneralSettings) Group() string { return "general" }

func (GeneralSettings) Defaults() GeneralSettings {
	return GeneralSettings{SiteName: "Laravel", SiteActive: true}
}

type SecretSettings struct {
	WebhookURL string            `json:"webhook_url"`
	Webhooks   map[string]string `json:"webhooks"`
	Visible    map[string]string `json:"visible"`
	Tags       []string          `json:"tags"`
}

func (SecretSettings) Group() string       { return "secret" }
func (SecretSettings) Encrypted() []string { return []string{"webhook_url", "webhooks"} }

func newApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{settings.New()},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite::memory:",
		// base64 of 32 x "a", the key the PHP fixtures below were encrypted with.
		"APP_KEY": "base64:YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE=",
	}), laraveltest.RefreshDatabase)
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func row(t *testing.T, client *laraveltest.Client, group, name, payload string) {
	t.Helper()
	ok(t, model.Create(client.Context(), &settings.Setting{Group: group, Name: name, Payload: db.NewJSON(jsontext.Value(payload))}))
}

func count(t *testing.T, client *laraveltest.Client) int {
	t.Helper()
	rows, err := model.Query[settings.Setting]().Get(client.Context())
	ok(t, err)
	return len(rows)
}

func TestMissingRowsReadAsDefaultsAndSaveRoundTrips(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	got, err := settings.Get[GeneralSettings](ctx)
	ok(t, err)
	if !reflect.DeepEqual(got, settings.Defaults[GeneralSettings]()) {
		t.Fatalf("Get = %+v, want defaults", got)
	}

	id := "G-123"
	changed := GeneralSettings{SiteName: "Acme", SiteActive: false, TrackingID: &id}
	ok(t, settings.Save(ctx, changed))
	got, err = settings.Get[GeneralSettings](ctx)
	ok(t, err)
	if !reflect.DeepEqual(got, changed) {
		t.Fatalf("Get = %+v, want %+v", got, changed)
	}
	if n := count(t, client); n != 3 {
		t.Fatalf("rows = %d, want 3", n)
	}

	ok(t, settings.Save(ctx, settings.Defaults[GeneralSettings]()))
	got, err = settings.Get[GeneralSettings](ctx)
	ok(t, err)
	if !reflect.DeepEqual(got, settings.Defaults[GeneralSettings]()) {
		t.Fatalf("Get = %+v, want defaults", got)
	}
	if n := count(t, client); n != 3 {
		t.Fatalf("rows = %d, want 3 (upserts, no duplicates)", n)
	}
}

func TestReadsRowsWrittenLikeSpatieAndKeepsLockedOnes(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	// spatie stores json_encode($value) per property; other groups are ignored.
	row(t, client, "general", "site_name", `"From PHP"`)
	row(t, client, "other", "site_active", `false`)
	got, err := settings.Get[GeneralSettings](ctx)
	ok(t, err)
	if got.SiteName != "From PHP" || !got.SiteActive {
		t.Fatalf("Get = %+v", got)
	}

	locked, err := model.Query[settings.Setting]().WhereEq("name", "site_name").First(ctx)
	ok(t, err)
	ok(t, model.Update(ctx, &locked, db.Values{"locked": true}))
	ok(t, settings.Save(ctx, settings.Defaults[GeneralSettings]()))
	got, err = settings.Get[GeneralSettings](ctx)
	ok(t, err)
	if got.SiteName != "From PHP" {
		t.Fatalf("locked row overwritten: %q", got.SiteName)
	}
}

func TestEncryptedPropertiesAreSharedWithPHP(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	// Laravel's encrypt($value) output, made by PHP with the test APP_KEY.
	row(t, client, "secret", "webhook_url", `"eyJpdiI6InpEZW4yenE1cUNFNGpPejJFSVR3eUE9PSIsInZhbHVlIjoiRGFaZ0V6Z1Y5dWh6Q3JKaEtDcHlhSWt6aVwvQW9WR2pDSGtwNG9RY1FYdWluUzI0UTZuUHR6SnJkbzdTYjhVXC9rS2d5Y0ZoRmF4TFJsRzdRMGZZVDB1UT09IiwibWFjIjoiMmZiMGY0NGJjNjI2M2U3Yjc3ODdmMDcyNTljODEwNWY3NjQxYjEyNDZjOWI5ZjUzZmYwMTk2NmU0N2ZjZmU5ZSIsInRhZyI6IiJ9"`)
	row(t, client, "secret", "webhooks", `"eyJpdiI6InVienhNbnhuSzJaMTFBOUFcLzBaVEhnPT0iLCJ2YWx1ZSI6Ino3enh0YzBkVlA5djltSFNSc1krdHUzMDMxTmg3S0owRGRvcEhDQldtZ2hDUU10SVo3MmpMQjYwNzVaTENlRTVudmdWbG45TmV3TVg4eWVTR3RqanZ3PT0iLCJtYWMiOiI3NjA5NGIyZTAwZjY3ZjI2MWY3Y2IwN2Q3MGFkMzVjYzhkMTZlODA3YmQxMjRhMGRmNGE4YjZmMjM5Nzc1YTBmIiwidGFnIjoiIn0="`)
	// PHP stores an empty array as [], even for a map; a list field keeps it.
	row(t, client, "secret", "visible", `[]`)
	row(t, client, "secret", "tags", `[]`)

	got, err := settings.Get[SecretSettings](ctx)
	ok(t, err)
	if got.WebhookURL != "https://discord.com/api/webhooks/1/secret" {
		t.Fatalf("webhook_url = %q", got.WebhookURL)
	}
	if got.Webhooks["ERROR"] != "https://e" {
		t.Fatalf("webhooks = %v", got.Webhooks)
	}
	if got.Visible == nil || len(got.Visible) != 0 || got.Tags == nil {
		t.Fatalf("visible = %#v, tags = %#v", got.Visible, got.Tags)
	}

	got.WebhookURL = "https://new"
	ok(t, settings.Save(ctx, got))
	stored, err := model.Query[settings.Setting]().WhereEq("name", "webhook_url").First(ctx)
	ok(t, err)
	var payload string
	ok(t, json.Unmarshal(stored.Payload.V, &payload))
	if strings.Contains(payload, "new") {
		t.Fatalf("stored in clear: %s", payload)
	}
	plain, err := crypt.DecryptString(ctx, payload)
	ok(t, err)
	if plain != `s:11:"https://new";` {
		t.Fatalf("plain = %s", plain)
	}
	again, err := settings.Get[SecretSettings](ctx)
	ok(t, err)
	if !reflect.DeepEqual(again, got) {
		t.Fatalf("Get = %+v, want %+v", again, got)
	}
}
