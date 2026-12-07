package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSONRejectsUnknownFields(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"known":"x","unknown":1}`))
	var body struct {
		Known string `json:"known"`
	}
	err := DecodeJSON(req, &body)
	if err == nil {
		t.Fatal("expected unknown field error")
	}
}

func TestDecodeJSONRejectsTrailingObject(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"known":"x"}{"known":"y"}`))
	var body struct {
		Known string `json:"known"`
	}
	if err := DecodeJSON(req, &body); err == nil {
		t.Fatal("expected trailing data error")
	}
}

func TestWriteErrorIncludesCode(t *testing.T) {
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	WriteError(recorder, req, NewAPIError(http.StatusForbidden, "FORBIDDEN", "denied"))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"FORBIDDEN"`) {
		t.Fatalf("body=%s", recorder.Body.String())
	}
}

func TestAPIErrorUnwrap(t *testing.T) {
	base := errors.New("base")
	err := &APIError{Status: 500, Code: "INTERNAL", Message: "wrapped", Err: base}
	if !errors.Is(err, base) {
		t.Fatal("expected unwrap to expose base error")
	}
}
