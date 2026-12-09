package settings

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPHPSerializeRoundTrips(t *testing.T) {
	value := decodeJSON([]byte(`{"ERROR": "https://x/é", "list": [1, 2.5, true, null], "5": "five"}`))
	text := phpSerialize(value)
	if !strings.Contains(text, `s:12:"https://x/é";`) {
		t.Errorf("byte length: %s", text)
	}
	if !strings.Contains(text, `i:5;s:4:"five";`) {
		t.Errorf("integer-like keys: %s", text)
	}
	for in, want := range map[string]any{
		text:            value,
		`s:5:"hello";`:  "hello",
		"a:0:{}":        []any{},
		"i:42;":         json.Number("42"),
		"b:1;":          true,
		"N;":            nil,
		`s:5:"hi";`:     "invalid",
		"a:1:{i:0;N;}x": "invalid",
	} {
		got, ok := phpUnserialize(in)
		if want == "invalid" {
			if ok {
				t.Errorf("%q: want invalid, got %v", in, got)
			}
			continue
		}
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%q = %#v, %v; want %#v", in, got, ok, want)
		}
	}
}
