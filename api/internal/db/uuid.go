// Shared pgtype.UUID helpers. Centralised here so persister, drain worker,
// review processor, and any future caller all share one implementation
// instead of drifting into copies that disagree at the edges (e.g. how to
// render an invalid UUID — empty string vs. "00000000-…").

package db

import (
	"github.com/jackc/pgx/v5/pgtype"
)

// ParseUUID converts a hex/canonical UUID string into a pgtype.UUID. Returns
// an error for malformed input — callers in the request hot path treat that
// as a 400 / bad event rather than a panic.
func ParseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return u, err
	}
	return u, nil
}

// UUIDString renders a pgtype.UUID as canonical 8-4-4-4-12 hex. Returns the
// empty string when !Valid so a missing-or-zero UUID never reads back as
// "00000000-…" by accident — callers (logging, JSON serialisation) want a
// clear "absent" signal.
func UUIDString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	const hex = "0123456789abcdef"
	out := make([]byte, 36)
	j := 0
	for i := 0; i < 16; i++ {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out[j] = '-'
			j++
		}
		out[j] = hex[u.Bytes[i]>>4]
		out[j+1] = hex[u.Bytes[i]&0x0f]
		j += 2
	}
	return string(out)
}
