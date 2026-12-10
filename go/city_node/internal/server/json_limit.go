package server

import (
	"encoding/json"
	"errors"
	"net/http"
)

const maxJSONRequestBytes int64 = 1 << 20

// decodeLimitedJSON 统一限制 JSON 请求体上限（1 MiB），区分超限 413 与语法错误 400
func decodeLimitedJSON(w http.ResponseWriter, r *http.Request, dst any) int {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONRequestBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return http.StatusRequestEntityTooLarge
		}
		return http.StatusBadRequest
	}
	return 0
}
