package settings

// PHP serialize()/unserialize() for JSON values: Laravel's encrypt($value) encrypts the
// PHP-serialized value, so encrypted settings use the same format to be shared with PHP.

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// phpSerialize encodes a value decoded with json.Decoder.UseNumber.
func phpSerialize(value any) string {
	switch v := value.(type) {
	case nil:
		return "N;"
	case bool:
		if v {
			return "b:1;"
		}
		return "b:0;"
	case json.Number:
		if strings.ContainsAny(string(v), ".eE") {
			return "d:" + string(v) + ";"
		}
		return "i:" + string(v) + ";"
	case string:
		return "s:" + strconv.Itoa(len(v)) + `:"` + v + `";`
	case []any:
		var b strings.Builder
		for i, item := range v {
			b.WriteString("i:" + strconv.Itoa(i) + ";" + phpSerialize(item))
		}
		return "a:" + strconv.Itoa(len(v)) + ":{" + b.String() + "}"
	case map[string]any:
		var b strings.Builder
		for _, key := range slices.Sorted(maps.Keys(v)) {
			// PHP turns integer-like string keys into integer keys.
			if n, err := strconv.ParseInt(key, 10, 64); err == nil && strconv.FormatInt(n, 10) == key {
				b.WriteString("i:" + key + ";")
			} else {
				b.WriteString(phpSerialize(key))
			}
			b.WriteString(phpSerialize(v[key]))
		}
		return "a:" + strconv.Itoa(len(v)) + ":{" + b.String() + "}"
	}
	panic("settings: unexpected JSON value") // ponytail: values always come from decodeJSON
}

// phpUnserialize decodes a serialized scalar or array (objects are refused).
func phpUnserialize(text string) (any, bool) {
	p := &parser{text: text}
	value, ok := p.value()
	return value, ok && p.at == len(text)
}

type parser struct {
	text string
	at   int
}

func (p *parser) value() (any, bool) {
	if p.at >= len(p.text) {
		return nil, false
	}
	tag := p.text[p.at]
	if tag == 'N' {
		return nil, p.expect("N;")
	}
	if !p.expect(string(tag) + ":") {
		return nil, false
	}
	switch tag {
	case 'b':
		s, ok := p.until(';')
		return s == "1", ok
	case 'i':
		s, ok := p.until(';')
		if _, err := strconv.ParseInt(s, 10, 64); !ok || err != nil {
			return nil, false
		}
		return json.Number(s), true
	case 'd':
		s, ok := p.until(';')
		if _, err := strconv.ParseFloat(s, 64); !ok || err != nil {
			return nil, false
		}
		return json.Number(s), true
	case 's':
		return p.string()
	case 'a':
		s, ok := p.until(':')
		n, err := strconv.Atoi(s)
		if !ok || err != nil || n < 0 || !p.expect("{") {
			return nil, false
		}
		keys, items := make([]string, n), make([]any, n)
		list := true
		for i := range n {
			key, ok := p.value()
			switch k := key.(type) {
			case string:
				keys[i] = k
			case json.Number:
				keys[i] = string(k)
			default:
				return nil, false
			}
			if !ok {
				return nil, false
			}
			if items[i], ok = p.value(); !ok {
				return nil, false
			}
			list = list && keys[i] == strconv.Itoa(i)
		}
		if !p.expect("}") {
			return nil, false
		}
		if list {
			return items, true
		}
		m := make(map[string]any, n)
		for i, key := range keys {
			m[key] = items[i]
		}
		return m, true
	}
	return nil, false
}

func (p *parser) string() (any, bool) {
	s, ok := p.until(':')
	n, err := strconv.Atoi(s)
	if !ok || err != nil || n < 0 || !p.expect(`"`) || p.at+n > len(p.text) {
		return nil, false
	}
	text := p.text[p.at : p.at+n]
	p.at += n
	return text, p.expect(`";`)
}

func (p *parser) until(end byte) (string, bool) {
	i := strings.IndexByte(p.text[p.at:], end)
	if i < 0 {
		return "", false
	}
	s := p.text[p.at : p.at+i]
	p.at += i + 1
	return s, true
}

func (p *parser) expect(prefix string) bool {
	if !strings.HasPrefix(p.text[p.at:], prefix) {
		return false
	}
	p.at += len(prefix)
	return true
}
