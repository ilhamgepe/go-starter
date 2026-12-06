package identity

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"starter-app/internal/platform/errs"
)

func TestRegisterInput_Validate(t *testing.T) {
	valid := RegisterInput{Name: "Ada", Email: "ada@example.com", Password: "s3cretpass"}

	tests := []struct {
		name       string
		mutate     func(*RegisterInput)
		wantFields []string // fields with a problem; nil means valid
	}{
		{"valid", func(*RegisterInput) {}, nil},
		{"normalizes before validating", func(in *RegisterInput) {
			in.Name, in.Email = "  Ada  ", "  ADA@Example.COM "
		}, nil},
		{"everything missing", func(in *RegisterInput) { *in = RegisterInput{} }, []string{"email", "name", "password"}},
		{"blank name", func(in *RegisterInput) { in.Name = "   " }, []string{"name"}},
		{"name too long", func(in *RegisterInput) { in.Name = strings.Repeat("a", 101) }, []string{"name"}},
		{"name limit counts runes", func(in *RegisterInput) { in.Name = strings.Repeat("é", 100) }, nil},
		{"invalid email", func(in *RegisterInput) { in.Email = "not-an-email" }, []string{"email"}},
		{"display-name email form", func(in *RegisterInput) { in.Email = "Ada <ada@example.com>" }, []string{"email"}},
		{"short password", func(in *RegisterInput) { in.Password = "1234567" }, []string{"password"}},
		{"password over bcrypt limit", func(in *RegisterInput) { in.Password = strings.Repeat("x", 73) }, []string{"password"}},
		{"password at bcrypt limit", func(in *RegisterInput) { in.Password = strings.Repeat("x", 72) }, nil},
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

func TestRegisterInput_Normalize(t *testing.T) {
	in := RegisterInput{Name: "  Ada Lovelace ", Email: " ADA@Example.com  ", Password: " keep spaces "}
	in.normalize()
	want := RegisterInput{Name: "Ada Lovelace", Email: "ada@example.com", Password: " keep spaces "}
	if in != want {
		t.Fatalf("got %+v, want %+v", in, want)
	}
}
