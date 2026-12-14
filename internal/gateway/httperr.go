package gateway

import (
	"encoding/json"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WriteJSON(w http.ResponseWriter, statusCode int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, statusCode int, code, message string) {
	WriteJSON(w, statusCode, ErrorBody{Error: ErrorDetail{Code: code, Message: message}})
}

func MapGRPC(w http.ResponseWriter, err error) {
	st, ok := status.FromError(err)
	if !ok {
		WriteError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	switch st.Code() {
	case codes.InvalidArgument:
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", st.Message())
	case codes.Unauthenticated:
		WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", st.Message())
	case codes.AlreadyExists:
		WriteError(w, http.StatusConflict, "CONFLICT", st.Message())
	case codes.FailedPrecondition:
		WriteError(w, http.StatusConflict, "BUDGET_EXCEEDED", st.Message())
	case codes.NotFound:
		WriteError(w, http.StatusNotFound, "NOT_FOUND", st.Message())
	default:
		WriteError(w, http.StatusInternalServerError, "INTERNAL", st.Message())
	}
}
