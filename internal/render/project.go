package render

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// Projection is a value reduced to a set of fields. It serializes like the
// original value; as a table it keeps the fields in the order asked for.
type Projection struct {
	value  any // map[string]any or []any
	fields []string
}

// Project keeps only the named top-level fields of an object, or of each object
// in a collection. The second result lists the fields the value does not have,
// and the third the ones it does. A value without fields is returned unchanged.
func Project(v any, fields []string) (projected any, unknown, known []string, err error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, nil, nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var decoded any
	if err := dec.Decode(&decoded); err != nil {
		return nil, nil, nil, err
	}

	var objects []map[string]any
	switch val := decoded.(type) {
	case map[string]any:
		objects = []map[string]any{val}
	case []any:
		for _, item := range val {
			obj, ok := item.(map[string]any)
			if !ok {
				return v, nil, nil, nil
			}
			objects = append(objects, obj)
		}
	default:
		return v, nil, nil, nil
	}

	present := map[string]bool{}
	for _, obj := range objects {
		for k := range obj {
			present[k] = true
			if !slices.Contains(fields, k) {
				delete(obj, k)
				continue
			}
			obj[k] = plainNumbers(obj[k])
		}
	}
	known = SortedKeys(present)
	if len(objects) > 0 {
		for _, f := range fields {
			if !present[f] {
				unknown = append(unknown, f)
			}
		}
	}
	return Projection{value: decoded, fields: fields}, unknown, known, nil
}

// plainNumbers replaces json.Number, which YAML would quote as a string.
func plainNumbers(v any) any {
	switch val := v.(type) {
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return i
		}
		if f, err := val.Float64(); err == nil {
			return f
		}
		return val.String()
	case map[string]any:
		for k := range val {
			val[k] = plainNumbers(val[k])
		}
	case []any:
		for i := range val {
			val[i] = plainNumbers(val[i])
		}
	}
	return v
}

// table lays out the projected fields: one row per object for a collection, one
// row per field for a single object.
func (p Projection) table() *Table {
	switch val := p.value.(type) {
	case map[string]any:
		t := NewTable("FIELD", "VALUE")
		for _, f := range p.fields {
			if v, ok := val[f]; ok {
				t.Add(f, cellValue(v))
			}
		}
		return t
	case []any:
		if len(val) == 0 {
			return NewTable()
		}
		header := make([]string, len(p.fields))
		for i, f := range p.fields {
			header[i] = strings.ToUpper(f)
		}
		t := NewTable(header...)
		for _, item := range val {
			obj := item.(map[string]any)
			row := make([]string, len(p.fields))
			for i, f := range p.fields {
				row[i] = cellValue(obj[f])
			}
			t.Add(row...)
		}
		return t
	}
	return NewTable()
}
