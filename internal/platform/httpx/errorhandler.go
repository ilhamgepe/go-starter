package httpx

import (
	"context"
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/errs"
)

// ErrorBody is the JSON shape of every error response:
//
//	{"error": {"code": "not_found", "message": "user not found"}}
//	{"error": {"code": "validation_failed", "message": "...", "fields": {"email": ["is required"]}}}
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code      string              `json:"code"`
	Message   string              `json:"message"`
	Fields    map[string][]string `json:"fields,omitempty"`
	RequestID string              `json:"request_id,omitempty"`
}

// ErrorHandler is the single place where errors become HTTP responses.
// Logging is done by the request logger middleware (it sees the same error).
func ErrorHandler(c *echo.Context, err error) {
	if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
		return
	}

	status, body := toResponse(err)
	body.Error.RequestID = c.Response().Header().Get(echo.HeaderXRequestID)

	var werr error
	if c.Request().Method == http.MethodHead {
		werr = c.NoContent(status)
	} else {
		werr = c.JSON(status, body)
	}
	if werr != nil {
		c.Logger().ErrorContext(c.Request().Context(), "write error response", "error", werr)
	}
}

func toResponse(err error) (int, ErrorBody) {
	if v, ok := errors.AsType[*errs.ValidationError](err); ok {
		return http.StatusUnprocessableEntity, ErrorBody{ErrorDetail{
			Code:    "validation_failed",
			Message: "request validation failed",
			Fields:  v.Fields,
		}}
	}

	if e, ok := errors.AsType[*errs.Error](err); ok && e.Kind != errs.KindInternal {
		return statusOf(e.Kind), ErrorBody{ErrorDetail{Code: e.Kind.String(), Message: e.Message}}
	}

	// The request deadline (ContextTimeout middleware) ran out somewhere down
	// the call chain: tell the client to retry rather than report a bug.
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusServiceUnavailable, ErrorBody{ErrorDetail{
			Code:    "timeout",
			Message: "request timed out",
		}}
	}

	// Errors produced by echo itself: unknown route, method not allowed, bind
	// errors, body limit, ... Echo returns these unwrapped, so only the outermost
	// error is checked: a status code buried in the chain (e.g. a 404 from an
	// upstream API client wrapped by a service) must stay a 500.
	if sc, ok := err.(echo.HTTPStatusCoder); ok {
		if status := sc.StatusCode(); status != 0 && status < 500 {
			msg := http.StatusText(status)
			if he, ok := sc.(*echo.HTTPError); ok && he.Message != "" {
				msg = he.Message
			}
			return status, ErrorBody{ErrorDetail{Code: codeOf(status), Message: msg}}
		}
	}

	// Everything else is unexpected: hide details from the client.
	return http.StatusInternalServerError, ErrorBody{ErrorDetail{
		Code:    "internal",
		Message: "internal server error",
	}}
}

func statusOf(k errs.Kind) int {
	switch k {
	case errs.KindInvalid:
		return http.StatusBadRequest
	case errs.KindNotFound:
		return http.StatusNotFound
	case errs.KindConflict:
		return http.StatusConflict
	case errs.KindUnauthorized:
		return http.StatusUnauthorized
	case errs.KindForbidden:
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

func codeOf(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "bad_request"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusMethodNotAllowed:
		return "method_not_allowed"
	case http.StatusRequestEntityTooLarge:
		return "payload_too_large"
	case http.StatusUnsupportedMediaType:
		return "unsupported_media_type"
	case http.StatusTooManyRequests:
		return "too_many_requests"
	default:
		return "error"
	}
}
