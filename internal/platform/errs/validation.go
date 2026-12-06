package errs

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ValidationError collects per-field input problems.
//
// Usage:
//
//	var v errs.ValidationError
//	if in.Name == "" {
//		v.Add("name", "is required")
//	}
//	if err := v.Err(); err != nil {
//		return err
//	}
//
// Always return v.Err() (never &v directly): it returns a nil error when there
// are no problems, avoiding Go's "non-nil interface holding a nil pointer" trap.
type ValidationError struct {
	Fields map[string][]string `json:"fields"`
}

// Add records a problem for field. Multiple messages per field are kept.
func (v *ValidationError) Add(field, msg string) {
	if v.Fields == nil {
		v.Fields = make(map[string][]string)
	}
	v.Fields[field] = append(v.Fields[field], msg)
}

// Addf is Add with fmt.Sprintf formatting.
func (v *ValidationError) Addf(field, format string, args ...any) {
	v.Add(field, fmt.Sprintf(format, args...))
}

// Has reports whether field already has a problem (handy to skip further checks).
func (v *ValidationError) Has(field string) bool { return len(v.Fields[field]) > 0 }

// Empty reports whether no problems were recorded.
func (v *ValidationError) Empty() bool { return len(v.Fields) == 0 }

// Err returns v as an error, or nil if no problems were recorded.
func (v *ValidationError) Err() error {
	if v.Empty() {
		return nil
	}
	return v
}

func (v *ValidationError) Error() string {
	keys := slices.Sorted(maps.Keys(v.Fields))
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+strings.Join(v.Fields[k], ", "))
	}
	return "validation failed: " + strings.Join(parts, "; ")
}
