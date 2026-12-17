package controllers

import (
	"encoding/json"
	"log"
	"net/http"
)

func response(success bool, message string, data any) []byte {
	jsonResponse, err := json.Marshal(map[string]any{
		"success": success,
		"message": message,
		"data":    data,
	})
	if err != nil {
		log.Printf("error happened in JSON marshal: %s", err)
		return []byte(`{"success":false,"message":"internal error","data":null}`)
	}

	return jsonResponse
}

// writeJSON sets the headers before WriteHeader; headers set afterwards are ignored.
func writeJSON(w http.ResponseWriter, status int, success bool, message string, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(response(success, message, data))
}
