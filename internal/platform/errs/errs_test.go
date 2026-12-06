package errs

import (
	"errors"
	"fmt"
	"testing"
)

func TestValidationError_ErrIsNilWhenEmpty(t *testing.T) {
	var v ValidationError
	if err := v.Err(); err != nil {
		t.Fatalf("want nil, got %v", err)
	}
	v.Add("email", "is required")
	v.Add("email", "must be valid")
	err := v.Err()
	if err == nil {
		t.Fatal("want error")
	}
	if got, ok := errors.AsType[*ValidationError](fmt.Errorf("wrapped: %w", err)); !ok || len(got.Fields["email"]) != 2 {
		t.Fatalf("errors.As through wrap failed: %v", got)
	}
}

func TestKind(t *testing.T) {
	err := fmt.Errorf("svc: %w", NotFound("user not found"))
	if !IsKind(err, KindNotFound) || KindOf(err) != KindNotFound {
		t.Fatal("kind lost through wrapping")
	}
	if KindOf(errors.New("boom")) != KindInternal {
		t.Fatal("plain error should be internal")
	}
}
