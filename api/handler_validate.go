package api

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// requirePost answers 405 and returns false for any other method than POST.
func requirePost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		writeError(w, fmt.Errorf("method %s is not allowed", r.Method), http.StatusMethodNotAllowed)
		return false
	}
	return true
}

func decodeValidateRequest(r *http.Request, payload any) error {
	if err := json.NewDecoder(r.Body).Decode(payload); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}
