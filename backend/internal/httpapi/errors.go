package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeJSON menulis v sebagai JSON dengan status yang diberikan.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json response", "err", err)
	}
}

type fieldErrorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields"`
}

// writeFieldErrors menulis 400 invalid_input beserta pesan per kolom form (boleh kosong, mis. body rusak).
func writeFieldErrors(w http.ResponseWriter, fields map[string]string) {
	if fields == nil {
		fields = map[string]string{}
	}
	writeJSON(w, http.StatusBadRequest, map[string]fieldErrorDetail{
		"error": {Code: "invalid_input", Message: "Periksa kembali isian Anda.", Fields: fields},
	})
}

// writeError menulis error envelope standar: {"error": {"code", "message"}}.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]errorDetail{"error": {Code: code, Message: message}})
}
