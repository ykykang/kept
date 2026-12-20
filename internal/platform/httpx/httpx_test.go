package httpx

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"kept/internal/platform/kernel"
)

func decode(t *testing.T, err error) (int, errBody, string) {
	t.Helper()
	w := httptest.NewRecorder()
	WriteErr(w, err)
	var b errBody
	if e := json.Unmarshal(w.Body.Bytes(), &b); e != nil {
		t.Fatal(e)
	}
	return w.Code, b, w.Header().Get("Retry-After")
}

func TestWriteErrShape(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"default invalid", kernel.Invalid("bad"), 400, "invalid"},
		{"default not found", kernel.NotFound("nope"), 404, "not_found"},
		{"specific code", kernel.WithCode(kernel.Conflict("in use"), "account_in_use"), 409, "account_in_use"},
		{"unauthorized", kernel.Unauthorized("x"), 401, "unauthorized"},
		{"api error", Bad("oops"), 400, "bad_request"},
		{"too large", &APIError{413, "big"}, 413, "payload_too_large"},
		{"constraint", errors.New("FOREIGN KEY constraint failed"), 400, "constraint_violation"},
		{"internal", errors.New("boom"), 500, "internal"},
	}
	for _, c := range cases {
		status, b, _ := decode(t, c.err)
		if status != c.status || b.Code != c.code || b.Error == "" {
			t.Errorf("%s: got %d %+v, want %d code %q", c.name, status, b, c.status, c.code)
		}
	}
}

func TestWriteErrParamsAndRetryAfter(t *testing.T) {
	_, b, _ := decode(t, kernel.WithCode(kernel.Invalid("too long"), "note_too_long", "max", 500))
	if b.Params["max"] != float64(500) {
		t.Errorf("params = %v", b.Params)
	}
	status, b, retry := decode(t, kernel.RateLimited(30))
	if status != 429 || b.Code != "rate_limited" || retry != "30" {
		t.Errorf("rate limited: %d %+v retry=%q", status, b, retry)
	}
}

func TestWithCodeLeavesForeignErrorsAlone(t *testing.T) {
	e := errors.New("plain")
	if kernel.WithCode(e, "x") != e {
		t.Error("a non-kernel error must pass through unchanged")
	}
}
