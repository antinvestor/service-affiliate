// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"connectrpc.com/connect/v2"

	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

func decodeJSON(r *http.Request, dest any) error {
	defer func() { _ = r.Body.Close() }()
	return json.NewDecoder(r.Body).Decode(dest)
}

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func rpcErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, err.Error())
	case errors.Is(err, repository.ErrInvalid):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, repository.ErrDuplicate):
		return connect.NewError(connect.CodeAlreadyExists, err.Error())
	default:
		return connect.NewError(connect.CodeInternal, err.Error())
	}
}
