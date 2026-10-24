package apierror

import (
	"errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRPCErrorHTTPMapping(t *testing.T) {
	for code, want := range map[codes.Code]int{codes.PermissionDenied: 403, codes.NotFound: 404, codes.InvalidArgument: 400, codes.Unauthenticated: 401, codes.FailedPrecondition: 409, codes.ResourceExhausted: 429, codes.Unavailable: 503} {
		w := httptest.NewRecorder()
		Write(w, status.Error(code, "测试提示"))
		if w.Code != want || !strings.Contains(w.Body.String(), "测试提示") {
			t.Fatalf("%v: %d %s", code, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	Write(w, errors.New("private database details"))
	if w.Code != 500 || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Body.String())
	}
}
