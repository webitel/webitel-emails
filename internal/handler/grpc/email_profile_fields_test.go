package grpc

import (
	"testing"

	kiterrors "github.com/webitel/webitel-go-kit/pkg/errors"
)

func TestValidateEmailProfileFields(t *testing.T) {
	if err := validateEmailProfileFields([]string{"imap", "auth", "schema", "connection"}); err != nil {
		t.Fatalf("known fields: %v", err)
	}
	for _, name := range []string{"imap.host", "flow_id", " imap", ""} {
		if err := validateEmailProfileFields([]string{"name", name}); kiterrors.ID(err) != "email.profile.fields_invalid" {
			t.Errorf("%q: err = %v, want fields_invalid", name, err)
		}
	}
}
