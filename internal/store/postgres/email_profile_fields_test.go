package postgres

import (
	"testing"

	emailpb "github.com/webitel/webitel-emails/api/email/v1"
)

// The handler accepts every top-level field of the API resource, so the store
// must know how to read each of them.
func TestEmailProfileFieldsCoverAPIResource(t *testing.T) {
	known := map[string]bool{}
	for _, field := range emailProfileFields {
		known[field.name] = true
	}

	fields := (&emailpb.EmailProfile{}).ProtoReflect().Descriptor().Fields()
	for i := range fields.Len() {
		if name := string(fields.Get(i).Name()); !known[name] {
			t.Errorf("field %s has no read columns", name)
		}
	}
}
