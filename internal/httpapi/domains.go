package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
)

// Domain inventory and remap (#54, D63). The remap is an operator tool for the
// domains a wrong derivation created in the past (a worktree instance named
// after a uuid): it rewrites the scope of the entries of one domain and keeps
// the old name as provenance, without touching content or embeddings. It lives
// behind the API because a remote instance (production) is where those rows be.

// handleDomainsList serves GET /api/v1/domains.
func (s *Server) handleDomainsList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, apitypes.DomainsResponse{Domains: s.store.Domains()})
}

// handleDomainsRemap serves POST /api/v1/domains/remap.
func (s *Server) handleDomainsRemap(w http.ResponseWriter, r *http.Request) {
	var req apitypes.RemapDomainRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON body: "+err.Error())
		return
	}
	res, err := s.store.RemapDomain(r.Context(), req.From, req.To, req.DryRun, time.Now())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
