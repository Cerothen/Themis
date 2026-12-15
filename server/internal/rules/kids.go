package rules

import "encoding/json"

// Kids limits a query to some children. Nil means every child; an empty list means none.
type Kids []string

// One is a filter for a single child, or every child when id is empty.
func One(id string) Kids {
	if id == "" {
		return nil
	}
	return Kids{id}
}

// arg is the value for a `(? IS NULL OR x IN (SELECT value FROM json_each(?)))` pair.
func (k Kids) arg() any {
	if k == nil {
		return nil
	}
	b, _ := json.Marshal([]string(k))
	return string(b)
}

