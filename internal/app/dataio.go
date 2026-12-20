package app

import (
	"context"
	"net/http"

	"kept/internal/platform/httpx"
)

// Export, import and reset are whole-account operations, so they live next to the state read model
// they are built on.

// getExport: GET /api/v1/export. A full copy of the user's data (the backup file). It runs in a read
// snapshot, after due recurring transactions were materialised (see dueSensitive).
func (s *server) getExport(w http.ResponseWriter, r *http.Request) {
	st, err := s.loadState(r.Context(), uid(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, st)
}

// ImportResult says how much an import brought in.
type ImportResult struct {
	Accounts     int `json:"accounts"`
	Transactions int `json:"transactions"`
	Recurring    int `json:"recurring"`
	Goals        int `json:"goals"`
	Loans        int `json:"loans"`
}

// postImport: POST /api/v1/imports. Replaces everything the user has with the contents of an export file.
// It is all or nothing: one transaction, so a bad file leaves the existing data untouched.
func (s *server) postImport(w http.ResponseWriter, r *http.Request) {
	var st State
	if !httpx.Decode(w, r, &st) {
		return
	}
	err := s.uow.Do(r.Context(), func(ctx context.Context) error {
		return s.replaceState(ctx, uid(r), &st)
	})
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, ImportResult{Accounts: len(st.Accounts), Transactions: len(st.Tx), Recurring: len(st.Recurring), Goals: len(st.Goals), Loans: len(st.Loans)})
}

// deleteData: DELETE /api/v1/data. Wipes the user's data and leaves a fresh account: the default
// buckets, categories and income types, in the default currency.
func (s *server) deleteData(w http.ResponseWriter, r *http.Request) {
	err := s.uow.Do(r.Context(), func(ctx context.Context) error {
		if err := s.replaceState(ctx, uid(r), &State{Currency: "IDR"}); err != nil {
			return err
		}
		return s.ledger.SeedDefaults(ctx, uid(r))
	})
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
