package httpx

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// PathUUID reads a UUID path parameter, returning a 400 rather than a 404 when
// it is malformed — the resource cannot be missing if the id was never valid.
func PathUUID(r *http.Request, name string) (uuid.UUID, error) {
	raw := chi.URLParam(r, name)
	if raw == "" {
		return uuid.Nil, BadRequest("missing_path_param", fmt.Sprintf("%s is required.", name))
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, BadRequest("invalid_id", fmt.Sprintf("%q is not a valid id.", raw))
	}
	return id, nil
}

// QueryInt reads an integer query parameter, clamped to [min, max].
func QueryInt(r *http.Request, name string, fallback, min, max int) int {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}
