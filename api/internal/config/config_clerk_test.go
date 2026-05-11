package config

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"
)

// Locks in the env-rename migration semantics: primary preferred, legacy
// accepted with a WARN, neither = panic.
func TestRequireEither_ClerkSecretKey(t *testing.T) {
	cases := []struct {
		name      string
		primary   string
		legacy    string
		wantValue string
		wantPanic bool
		wantWarn  bool
	}{
		{"primary only",           "sk_new", "",       "sk_new",   false, false},
		{"legacy only",            "",       "sk_old", "sk_old",   false, true},
		{"both — primary wins",    "sk_new", "sk_old", "sk_new",   false, false},
		{"neither — must panic",   "",       "",       "",         true,  false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CLERK_SECRET_KEY", c.primary)
			t.Setenv("CLERK_SECRET",     c.legacy)

			var buf bytes.Buffer
			defer func(orig *log.Logger) {
				log.SetOutput(orig.Writer())
			}(log.Default())
			log.SetOutput(&buf)

			got, panicked := safeCall(func() string {
				return requireEither("CLERK_SECRET_KEY", "CLERK_SECRET")
			})

			if c.wantPanic {
				if !panicked {
					t.Fatalf("expected panic, got value %q", got)
				}
				return
			}
			if panicked {
				t.Fatalf("unexpected panic")
			}
			if got != c.wantValue {
				t.Fatalf("got %q, want %q", got, c.wantValue)
			}
			hasWarn := strings.Contains(buf.String(), "deprecated")
			if hasWarn != c.wantWarn {
				t.Fatalf("warn=%v, want %v (log=%q)", hasWarn, c.wantWarn, buf.String())
			}
		})
	}

	// Make sure the env this test exports doesn't leak: t.Setenv handles unset
	// at cleanup so any other test in the package sees the real environment.
	_ = os.Getenv
}

func safeCall(fn func() string) (val string, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			panicked = true
		}
	}()
	return fn(), false
}
