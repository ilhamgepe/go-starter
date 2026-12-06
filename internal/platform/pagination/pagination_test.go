package pagination

import (
	"encoding/base64"
	"testing"
	"time"
	"uuid"

	"starter-app/internal/platform/errs"
)

var ts = time.Date(2026, 12, 6, 10, 30, 0, 123456000, time.FixedZone("WIB", 7*3600))

func TestCursorRoundTrip_Int64(t *testing.T) {
	in := Cursor[int64]{CreatedAt: ts, ID: 9007199254740993} // > 2^53: must not lose precision
	out, err := Decode[int64](in.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if !out.CreatedAt.Equal(in.CreatedAt) || out.ID != in.ID {
		t.Fatalf("got %+v, want %+v", out, in)
	}
}

func TestCursorRoundTrip_UUID(t *testing.T) {
	in := Cursor[uuid.UUID]{CreatedAt: ts, ID: uuid.NewV7()}
	out, err := Decode[uuid.UUID](in.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if !out.CreatedAt.Equal(in.CreatedAt) || out.ID != in.ID {
		t.Fatalf("got %+v, want %+v", out, in)
	}
}

func TestDecode_Invalid(t *testing.T) {
	b64 := base64.RawURLEncoding.EncodeToString
	tests := []struct {
		name string
		in   string
	}{
		{"not base64", "!!!"},
		{"not json", b64([]byte("hello"))},
		{"missing time", b64([]byte(`{"i":1}`))},
		{"wrong id type", b64([]byte(`{"t":"2026-12-06T10:00:00Z","i":"abc"}`))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Decode[int64](tt.in); !errs.IsKind(err, errs.KindInvalid) {
				t.Fatalf("want KindInvalid, got %v", err)
			}
		})
	}
	// an int64 cursor must not decode as a uuid cursor
	c := Cursor[int64]{CreatedAt: ts, ID: 1}.Encode()
	if _, err := Decode[uuid.UUID](c); !errs.IsKind(err, errs.KindInvalid) {
		t.Fatalf("want KindInvalid, got %v", err)
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name      string
		limit     int
		wantLimit int
	}{
		{"zero uses default", 0, DefaultLimit},
		{"negative uses default", -5, DefaultLimit},
		{"in range kept", 50, 50},
		{"over max capped", 1000, MaxLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Parse[int64](Request{Limit: tt.limit})
			if err != nil {
				t.Fatal(err)
			}
			if p.Limit != tt.wantLimit || p.After != nil {
				t.Fatalf("got %+v", p)
			}
			if p.FetchLimit() != int32(tt.wantLimit+1) {
				t.Fatalf("FetchLimit = %d", p.FetchLimit())
			}
		})
	}

	p, err := Parse[int64](Request{Cursor: Cursor[int64]{CreatedAt: ts, ID: 7}.Encode()})
	if err != nil || p.After == nil || p.After.ID != 7 {
		t.Fatalf("got %+v, %v", p, err)
	}
	if _, err := Parse[int64](Request{Cursor: "bad"}); !errs.IsKind(err, errs.KindInvalid) {
		t.Fatalf("want KindInvalid, got %v", err)
	}
}

func TestBuild(t *testing.T) {
	type row struct {
		ID int64
		At time.Time
	}
	key := func(r row) Cursor[int64] { return Cursor[int64]{CreatedAt: r.At, ID: r.ID} }
	rows := func(n int) []row {
		out := make([]row, n)
		for i := range out {
			out[i] = row{ID: int64(n - i), At: ts.Add(-time.Duration(i) * time.Second)}
		}
		return out
	}

	t.Run("nil rows give empty items", func(t *testing.T) {
		p := Build[row](nil, 2, key)
		if p.Items == nil || len(p.Items) != 0 || p.HasMore || p.NextCursor != "" {
			t.Fatalf("got %+v", p)
		}
	})
	t.Run("exactly limit has no more", func(t *testing.T) {
		p := Build(rows(2), 2, key)
		if len(p.Items) != 2 || p.HasMore || p.NextCursor != "" {
			t.Fatalf("got %+v", p)
		}
	})
	t.Run("limit+1 trims and sets cursor", func(t *testing.T) {
		r := rows(3)
		p := Build(r, 2, key)
		if len(p.Items) != 2 || !p.HasMore {
			t.Fatalf("got %+v", p)
		}
		c, err := Decode[int64](p.NextCursor)
		if err != nil || c.ID != r[1].ID || !c.CreatedAt.Equal(r[1].At) {
			t.Fatalf("cursor %+v, %v; want last kept row %+v", c, err, r[1])
		}
	})
}
