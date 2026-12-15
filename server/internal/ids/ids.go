// Package ids generates the sortable ULID identifiers used for every entity.
package ids

import "github.com/oklog/ulid/v2"

// New returns a new ULID string.
func New() string { return ulid.Make().String() }
