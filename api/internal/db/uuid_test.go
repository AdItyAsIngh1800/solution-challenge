package db

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// Round-trip ParseUUID → UUIDString is the invariant every caller relies
// on; if it ever breaks, every UUID-stringified field in logs and audit
// metadata flips. Belt-and-braces lock-in.
func TestUUIDRoundTrip(t *testing.T) {
	cases := []string{
		"00000000-0000-0000-0000-000000000001",
		"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		"11111111-2222-3333-4444-555555555555",
	}
	for _, want := range cases {
		t.Run(want, func(t *testing.T) {
			u, err := ParseUUID(want)
			if err != nil {
				t.Fatalf("ParseUUID(%q): %v", want, err)
			}
			if got := UUIDString(u); got != want {
				t.Fatalf("round-trip: got %q, want %q", got, want)
			}
		})
	}
}

// Canonicalisation: ParseUUID must accept braces/uppercase forms (pgx
// supports them) and UUIDString must always emit the canonical lowercase
// 8-4-4-4-12 form so log lines and JSON payloads are stable to grep.
func TestParseUUID_AcceptsAlternateForms(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"},
		{"aaaaaaaabbbbccccddddeeeeeeeeeeee",     "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"},
	}
	for _, c := range cases {
		u, err := ParseUUID(c.in)
		if err != nil {
			t.Fatalf("ParseUUID(%q): %v", c.in, err)
		}
		if got := UUIDString(u); got != c.want {
			t.Fatalf("canonicalise %q: got %q, want %q", c.in, got, c.want)
		}
	}
}

// ParseUUID must reject malformed input — callers in the hot path treat
// this as "bad request" rather than panic-on-cast.
func TestParseUUID_RejectsMalformed(t *testing.T) {
	for _, bad := range []string{"", "not-a-uuid", "12345", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeXYZX"} {
		if _, err := ParseUUID(bad); err == nil {
			t.Fatalf("ParseUUID(%q) = nil err; want error", bad)
		}
	}
}

// UUIDString must return "" — not "00000000-…" — for an invalid UUID so
// log/JSON output has a clear "absent" signal that's easy to grep for.
func TestUUIDString_InvalidReturnsEmpty(t *testing.T) {
	var u pgtype.UUID // zero value: Valid == false
	if got := UUIDString(u); got != "" {
		t.Fatalf("UUIDString(invalid) = %q, want empty", got)
	}
}
