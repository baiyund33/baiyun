// Package apierror converts RPC business errors to stable HTTP JSON responses.
package apierror

import (
	"github.com/zeromicro/go-zero/rest/httpx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http"
)

func BadRequest(w http.ResponseWriter) {
	httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"message": "请求参数格式无效"})
}

func Write(w http.ResponseWriter, err error) {
	code, message := http.StatusInternalServerError, "请求失败，请稍后重试"
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.InvalidArgument:
			code = http.StatusBadRequest
		case codes.Unauthenticated:
			code = http.StatusUnauthorized
		case codes.PermissionDenied:
			code = http.StatusForbidden
		case codes.NotFound:
			code = http.StatusNotFound
		case codes.AlreadyExists, codes.Aborted, codes.FailedPrecondition:
			code = http.StatusConflict
		case codes.ResourceExhausted:
			code = http.StatusTooManyRequests
		case codes.Unavailable:
			code = http.StatusServiceUnavailable
		case codes.DeadlineExceeded:
			code = http.StatusGatewayTimeout
		}
		if st.Code() != codes.Unknown && st.Code() != codes.Internal {
			message = st.Message()
		}
	}
	httpx.WriteJson(w, code, map[string]string{"message": message})
}
