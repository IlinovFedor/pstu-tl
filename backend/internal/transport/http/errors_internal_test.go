package httptransport

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	ht "github.com/ogen-go/ogen/http"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

func TestStatusOf(t *testing.T) {
	for _, s := range errorStatuses {
		wrapped := fmt.Errorf("op: %w", s.err)
		status, code, ok := statusOf(wrapped)
		if !ok || status != s.status || code != s.code {
			t.Errorf("%v: got %d %s %v", s.err, status, code, ok)
		}
		if err := code.Validate(); err != nil {
			t.Errorf("%v: code %q is not in ErrorCode: %v", s.err, code, err)
		}
	}
	if status, code, ok := statusOf(ht.ErrNotImplemented); !ok || status != http.StatusNotImplemented || code != api.ErrorCodeCodeNotImplemented {
		t.Errorf("not implemented: %d %s", status, code)
	}
	for _, err := range []error{errors.New("boom"), models.ErrCannotWriteFile} {
		if status, code, ok := statusOf(err); ok || status != http.StatusInternalServerError || code != api.ErrorCodeCodeInternal {
			t.Errorf("%v: %d %s %v", err, status, code, ok)
		}
	}
}
