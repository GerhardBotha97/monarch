package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

type contextKey string

const (
	requestIDKey contextKey = "request_id"
	clientIPKey  contextKey = "client_ip"
)

type Problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	RequestID string `json:"request_id,omitempty"`
}

func RequestIDFrom(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}

func ClientIPFrom(ctx context.Context) string {
	value, _ := ctx.Value(clientIPKey).(string)
	return value
}

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.NewString()
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RealIP only honors forwarding headers when Monarch is deployed behind a
// trusted reverse proxy.
func RealIP(trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := remoteIP(r)
			if trustProxy {
				if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
					ip = strings.TrimSpace(strings.Split(forwarded, ",")[0])
				} else if real := strings.TrimSpace(r.Header.Get("X-Real-IP")); real != "" {
					ip = real
				}
			}
			ctx := context.WithValue(r.Context(), clientIPKey, ip)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func WriteProblem(w http.ResponseWriter, r *http.Request, status int, problemType, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Problem{
		Type:      problemType,
		Title:     title,
		Status:    status,
		Detail:    detail,
		RequestID: RequestIDFrom(r.Context()),
	})
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, model.ErrNotFound):
		WriteProblem(w, r, http.StatusNotFound, "urn:monarch:errors:not-found", "Not found", "The requested resource does not exist.")
	case errors.Is(err, model.ErrPasswordMismatch):
		WriteProblem(w, r, http.StatusUnprocessableEntity, "urn:monarch:errors:password-mismatch", "Current password incorrect", "The current password is incorrect.")
	case errors.Is(err, model.ErrInvalidCode):
		WriteProblem(w, r, http.StatusUnprocessableEntity, "urn:monarch:errors:invalid-code", "Invalid authenticator code", "The authenticator or recovery code is invalid.")
	case errors.Is(err, model.ErrConflict):
		WriteProblem(w, r, http.StatusConflict, "urn:monarch:errors:conflict", "Conflict", err.Error())
	case errors.Is(err, model.ErrInvalidTransition):
		WriteProblem(w, r, http.StatusConflict, "urn:monarch:errors:invalid-transition", "Invalid state transition", err.Error())
	case errors.Is(err, model.ErrInvalid):
		WriteProblem(w, r, http.StatusUnprocessableEntity, "urn:monarch:errors:validation", "Validation failed", err.Error())
	case errors.Is(err, model.ErrUnauthorized):
		WriteProblem(w, r, http.StatusUnauthorized, "urn:monarch:errors:unauthorized", "Authentication required", "A valid authenticated session is required.")
	case errors.Is(err, model.ErrForbidden):
		WriteProblem(w, r, http.StatusForbidden, "urn:monarch:errors:permission-denied", "Permission denied", "The credential lacks the required permission.")
	case errors.Is(err, model.ErrRateLimited):
		w.Header().Set("Retry-After", "60")
		WriteProblem(w, r, http.StatusTooManyRequests, "urn:monarch:errors:rate-limited", "Too many requests", "Authentication attempts are temporarily limited. Try again shortly.")
	default:
		WriteProblem(w, r, http.StatusInternalServerError, "urn:monarch:errors:internal", "Internal error", "The request could not be completed.")
	}
}

func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return DecodeJSONLimit(w, r, dst, 1<<20)
}

func DecodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: a JSON request body is required", model.ErrInvalid)
		}
		return fmt.Errorf("%w: %v", model.ErrInvalid, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: request body must contain a single JSON object", model.ErrInvalid)
	}
	return nil
}

func NewValidationError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", model.ErrInvalid, fmt.Sprintf(format, args...))
}
