package user

import "testing"

func TestCreateInput_Normalize(t *testing.T) {
	in := CreateInput{Name: "  Ada Lovelace ", Email: " ADA@Example.com  "}
	in.normalize()
	want := CreateInput{Name: "Ada Lovelace", Email: "ada@example.com"}
	if in != want {
		t.Fatalf("got %+v, want %+v", in, want)
	}
}
