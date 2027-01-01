package scenarios_test

import (
	"encoding/json"
	"fmt"
)

type (
	object map[string]any
	list   = []any
)

func asObject(value any) object {
	switch found := value.(type) {
	case object:
		return found
	case map[string]any:
		return found
	default:
		panic(fmt.Sprintf("not an object: %v", value))
	}
}

func (o object) field(name string) any {
	value, ok := o[name]
	if !ok {
		panic(fmt.Sprintf("no field %q in %v", name, map[string]any(o)))
	}

	return value
}

func (o object) obj(name string) object  { return asObject(o.field(name)) }
func (o object) text(name string) string { return fmt.Sprint(o.field(name)) }

// number reads an amount. JSON has only floats, which hold every amount exactly.
func (o object) number(name string) int {
	value, ok := o.field(name).(float64)
	if !ok {
		panic(fmt.Sprintf("%q is not a number: %v", name, o[name]))
	}

	return int(value)
}

func (o object) numbers(names ...string) []int {
	found := make([]int, len(names))
	for i, name := range names {
		found[i] = o.number(name)
	}

	return found
}

func (o object) items(name string) []object {
	values, ok := o.field(name).([]any)
	if !ok {
		panic(fmt.Sprintf("%q is not a list: %v", name, o[name]))
	}

	found := make([]object, len(values))
	for i, value := range values {
		found[i] = asObject(value)
	}

	return found
}

// column reads one field of every item.
func column(items []object, name string) []string {
	found := make([]string, len(items))
	for i, item := range items {
		found[i] = item.text(name)
	}

	return found
}

// where returns the first item whose field has the value, or nil.
func where(items []object, name string, value any) object {
	for _, item := range items {
		if fmt.Sprint(item[name]) == fmt.Sprint(value) {
			return item
		}
	}

	return nil
}

func decode(body []byte) object {
	found := object{}
	if len(body) == 0 {
		return found
	}

	if err := json.Unmarshal(body, &found); err != nil {
		panic(fmt.Sprintf("not a JSON object: %s", body))
	}

	return found
}
