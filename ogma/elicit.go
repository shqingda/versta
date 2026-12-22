package ogma

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// elicitField is a field of the form an MCP server asks the user to fill in.
type elicitField struct {
	Type, Title, Description string
	Enum                     []string
	EnumNames                []string
	OneOf                    []elicitChoice
	Items                    struct {
		Enum  []string
		AnyOf []elicitChoice
	}
}

type elicitChoice struct{ Const, Title string }

// choices are the values the field takes and what to call them.
func (f elicitField) choices() (values, names []string) {
	values, names = f.Enum, f.EnumNames
	if f.Type == "array" {
		values, names = f.Items.Enum, nil
	}
	for _, c := range slices.Concat(f.OneOf, f.Items.AnyOf) {
		values, names = append(values, c.Const), append(names, firstNonEmpty(c.Title, c.Const))
	}
	if len(names) != len(values) {
		names = values
	}
	return values, names
}

func (f elicitField) options() []string {
	if f.Type == "boolean" {
		return []string{"true", "false"}
	}
	_, names := f.choices()
	return names
}

// value is what said means for the field; false when it does not fit.
func (f elicitField) value(said string) (any, bool) {
	if said == "" {
		return nil, false
	}
	switch f.Type {
	case "boolean":
		b, err := strconv.ParseBool(strings.ToLower(said))
		return b, err == nil
	case "integer":
		n, err := strconv.ParseInt(said, 10, 64)
		return n, err == nil
	case "number":
		_, err := strconv.ParseFloat(said, 64)
		return json.Number(said), err == nil
	}
	values, names := f.choices()
	pick := func(s string) (string, bool) {
		s = strings.TrimSpace(s)
		if i := slices.Index(names, s); i >= 0 {
			return values[i], true
		}
		return s, slices.Contains(values, s)
	}
	if f.Type == "array" {
		var out []string
		for _, s := range strings.Split(said, ",") {
			v, ok := pick(s)
			if !ok {
				return nil, false
			}
			out = append(out, v)
		}
		return out, true
	}
	if len(values) == 0 {
		return said, true
	}
	return pick(said)
}
