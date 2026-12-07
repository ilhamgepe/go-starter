package user

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"starter-app/internal/platform/errs"
)

func TestCreateInput_Validate(t *testing.T) {
	valid := CreateInput{Name: "Ada", Email: "ada@example.com"}

	tests := []struct {
		name       string
		mutate     func(*CreateInput)
		wantFields []string // fields with a problem; nil means valid
	}{
		{"valid", func(*CreateInput) {}, nil},
		{"normalizes before validating", func(in *CreateInput) {
			in.Name, in.Email = "  Ada  ", "  ADA@Example.COM "
		}, nil},
		{"everything missing", func(in *CreateInput) { *in = CreateInput{} }, []string{"email", "name"}},
		{"blank name", func(in *CreateInput) { in.Name = "   " }, []string{"name"}},
		{"name too long", func(in *CreateInput) { in.Name = strings.Repeat("a", 101) }, []string{"name"}},
		{"name limit counts runes", func(in *CreateInput) { in.Name = strings.Repeat("é", 100) }, nil},
		{"invalid email", func(in *CreateInput) { in.Email = "not-an-email" }, []string{"email"}},
		{"display-name email form", func(in *CreateInput) { in.Email = "Ada <ada@example.com>" }, []string{"email"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := valid
			tt.mutate(&in)
			in.normalize()

			err := in.validate()
			if tt.wantFields == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			v, ok := errors.AsType[*errs.ValidationError](err)
			if !ok {
				t.Fatalf("want *errs.ValidationError, got %T (%v)", err, err)
			}
			got := slices.Sorted(maps.Keys(v.Fields))
			if !slices.Equal(got, tt.wantFields) {
				t.Fatalf("fields = %v, want %v (%v)", got, tt.wantFields, err)
			}
		})
	}
}

func TestCreateInput_Normalize(t *testing.T) {
	in := CreateInput{Name: "  Ada Lovelace ", Email: " ADA@Example.com  "}
	in.normalize()
	want := CreateInput{Name: "Ada Lovelace", Email: "ada@example.com"}
	if in != want {
		t.Fatalf("got %+v, want %+v", in, want)
	}
}
