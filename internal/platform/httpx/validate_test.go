package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/errs"
)

type sample struct {
	AuthorID int64   `json:"author_id" validate:"required,gt=0"`
	Name     string  `json:"name" validate:"notblank,max=5"`
	Email    string  `json:"email" validate:"notblank,email"`
	Note     *string `json:"note" validate:"omitempty,notblank,max=3"`
}

func TestValidate(t *testing.T) {
	ok := sample{AuthorID: 1, Name: "Ada", Email: "ada@example.com"}

	tests := []struct {
		name   string
		mutate func(*sample)
		want   map[string]string // field -> the single expected message; nil = valid
	}{
		{"valid", func(*sample) {}, nil},
		{"everything missing", func(s *sample) { *s = sample{} }, map[string]string{
			"author_id": "is required", "name": "is required", "email": "is required",
		}},
		{"negative id", func(s *sample) { s.AuthorID = -1 }, map[string]string{"author_id": "must be positive"}},
		{"whitespace only", func(s *sample) { s.Name = "   " }, map[string]string{"name": "is required"}},
		{"counts runes, not bytes", func(s *sample) { s.Name = "ééééé" }, nil},
		{"too long", func(s *sample) { s.Name = "éééééé" }, map[string]string{"name": "must be at most 5 characters"}},
		{"bad email", func(s *sample) { s.Email = "nope" }, map[string]string{"email": "must be a valid email address"}},
		{"nil pointer is skipped", func(s *sample) { s.Note = nil }, nil},
		{"blank pointer", func(s *sample) { s.Note = new(" ") }, map[string]string{"note": "is required"}},
		{"long pointer", func(s *sample) { s.Note = new("abcd") }, map[string]string{"note": "must be at most 3 characters"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := ok
			tt.mutate(&s)

			err := Validate(&s)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			v, isVal := errors.AsType[*errs.ValidationError](err)
			if !isVal {
				t.Fatalf("want *errs.ValidationError, got %T (%v)", err, err)
			}
			if len(v.Fields) != len(tt.want) {
				t.Fatalf("fields = %v, want %v", v.Fields, tt.want)
			}
			for f, msg := range tt.want {
				if got := v.Fields[f]; len(got) != 1 || got[0] != msg {
					t.Fatalf("%s = %v, want [%q]", f, got, msg)
				}
			}
		})
	}
}

func TestValidate_NotAStructIsInternal(t *testing.T) {
	err := Validate(42)
	if err == nil || errs.KindOf(err) != errs.KindInternal {
		t.Fatalf("err = %v, want an internal error", err)
	}
	if _, ok := errors.AsType[*errs.ValidationError](err); ok {
		t.Fatal("a programming error must not look like a client error")
	}
}

// The client must not be able to tell whether a tag or the service rejected
// the input: both travel as *errs.ValidationError through ErrorHandler.
func TestBindValid_SameResponseAsServiceValidation(t *testing.T) {
	render := func(err error) ErrorBody {
		t.Helper()
		e := echo.New()
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
		ErrorHandler(c, err)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", rec.Code)
		}
		var body ErrorBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}

	// Tag failure through the real bind path.
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":" "}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	c := e.NewContext(req, httptest.NewRecorder())
	var in sample
	tagErr := BindValid(c, &in)

	// The same failure as the service would report it.
	var v errs.ValidationError
	v.Add("name", "is required")
	svcErr := v.Err()

	got, want := render(tagErr), render(svcErr)
	if got.Error.Code != want.Error.Code || got.Error.Message != want.Error.Message {
		t.Fatalf("tag body %+v differs from service body %+v", got.Error, want.Error)
	}
	if len(got.Error.Fields["name"]) != 1 || got.Error.Fields["name"][0] != want.Error.Fields["name"][0] {
		t.Fatalf("fields differ: %v vs %v", got.Error.Fields, want.Error.Fields)
	}
}

func TestBindValid_MalformedJSONIsBadRequest(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	c := e.NewContext(req, httptest.NewRecorder())

	var in sample
	err := BindValid(c, &in)
	if sc, ok := err.(echo.HTTPStatusCoder); !ok || sc.StatusCode() != http.StatusBadRequest {
		t.Fatalf("err = %v, want echo 400", err)
	}
}

type line struct {
	Name string `json:"name" validate:"notblank"`
	Qty  int    `json:"qty" validate:"gte=1,lte=10"`
}

type order struct {
	Status   string   `json:"status" validate:"oneof=new paid"`
	Tags     []string `json:"tags" validate:"max=2,unique"`
	Password string   `json:"password" validate:"min=8"`
	Confirm  string   `json:"confirm" validate:"eqfield=Password"`
	Site     string   `json:"site" validate:"omitempty,url"`
	Lines    []line   `json:"lines" validate:"min=1,dive"`
	Contact  struct {
		Phone string `json:"phone" validate:"e164"`
	} `json:"contact"`
}

func TestValidate_MessagesAndPaths(t *testing.T) {
	o := order{
		Status:   "gone",
		Tags:     []string{"a", "a", "b"},
		Password: "short",
		Confirm:  "other",
		Site:     "not a url",
		Lines:    []line{{Name: "ok", Qty: 1}, {Name: " ", Qty: 11}},
	}
	o.Contact.Phone = "123"

	err := Validate(&o)
	v, ok := errors.AsType[*errs.ValidationError](err)
	if !ok {
		t.Fatalf("want *errs.ValidationError, got %T (%v)", err, err)
	}

	want := map[string]string{
		"status":        "must be one of: new, paid",
		"tags":          "must have at most 2 items",
		"password":      "must be at least 8 characters",
		"confirm":       "must match password",
		"site":          "must be a valid URL",
		"lines[1].name": "is required",
		"lines[1].qty":  "must be at most 10",
		"contact.phone": "must be a valid phone number in E.164 format",
	}
	if len(v.Fields) != len(want) {
		t.Fatalf("fields = %v, want %v", v.Fields, want)
	}
	for f, msg := range want {
		if got := v.Fields[f]; len(got) != 1 || got[0] != msg {
			t.Errorf("%s = %v, want [%q]", f, got, msg)
		}
	}
}
