package async

import (
	"bytes"
	"encoding/json"
	"testing"
)

// normaliseAuditDetails decides what lands in audit_log.details. The
// invariant we care about: downstream consumers (dashboard CSV export,
// `details->'…'` accessors, audit_log → S3 Glacier archive) can always
// assume the column holds a JSON array, never object/null/empty.
func TestNormaliseAuditDetails(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"nil → []",                    nil,                    "[]"},
		{"empty bytes → []",            []byte{},               "[]"},
		{"literal null → []",           []byte("null"),         "[]"},
		{"literal null with spaces → []", []byte(" null \n"),   "[]"},
		{"empty array passes through",  []byte("[]"),           "[]"},
		{"single-result array passes through",
			[]byte(`[{"rule_id":"r1","metric":"disparate_impact","threshold":0.8,"actual":0.61,"passed":false}]`),
			`[{"rule_id":"r1","metric":"disparate_impact","threshold":0.8,"actual":0.61,"passed":false}]`,
		},
		{"multi-result array passes through",
			[]byte(`[{"rule_id":"a","passed":true},{"rule_id":"b","passed":false}]`),
			`[{"rule_id":"a","passed":true},{"rule_id":"b","passed":false}]`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normaliseAuditDetails(c.in)
			if !bytes.Equal(got, []byte(c.want)) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
			// Whatever we hand to pgx must be valid JSON — otherwise the
			// JSONB column write fails and the audit log loses the event.
			var probe any
			if err := json.Unmarshal(got, &probe); err != nil {
				t.Fatalf("normaliser produced invalid JSON %q: %v", got, err)
			}
		})
	}
}

// json.Marshal(result.MetricResults) is exactly what the evaluate handler
// runs before passing bytes into the persister. Lock in that the round-trip
// for a *nil* slice — which would otherwise become the bytes "null" — is
// normalised to "[]" before reaching audit_log.
func TestNormalise_HandlesJSONMarshalOfNilSlice(t *testing.T) {
	var nilSlice []struct{ X int } // mirrors []engine.MetricResult
	marshaled, err := json.Marshal(nilSlice)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(marshaled) != "null" {
		t.Fatalf("sanity check failed: expected json.Marshal(nil) = \"null\", got %q", marshaled)
	}
	got := normaliseAuditDetails(marshaled)
	if string(got) != "[]" {
		t.Fatalf("got %q, want %q", got, "[]")
	}
}
