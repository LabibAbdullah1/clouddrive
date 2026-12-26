package api

import (
	"crypto/hmac"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"clouddrive/server/internal/db"
)

func (s *Server) handleClaimShare(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req struct {
		Token string `json:"token"`
		Exp   string `json:"exp"`
		Sig   string `json:"sig"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	token := strings.TrimSpace(req.Token)
	sig := strings.TrimSpace(req.Sig)
	if token == "" || sig == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "token and sig are required", false)
		return
	}
	var expUnix int64
	if strings.TrimSpace(req.Exp) != "" {
		parsed, err := strconv.ParseInt(strings.TrimSpace(req.Exp), 10, 64)
		if err != nil {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "signature tidak valid", false)
			return
		}
		expUnix = parsed
		if expUnix > 0 && time.Now().UTC().Unix() > expUnix {
			writeError(w, http.StatusGone, "EXPIRED", "link sudah kedaluwarsa", false)
			return
		}
	}
	if !hmac.Equal([]byte(sig), []byte(s.signShare(token, expUnix))) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "signature tidak valid", false)
		return
	}

	sh, err := s.db.GetActiveShareByTokenHash(r.Context(), hashShareToken(token))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "link tidak ditemukan atau sudah dicabut", false)
		return
	}
	if maxDL, mErr := s.db.GetShareMaxDownloads(r.Context(), sh.ShareID); mErr == nil && maxDL > 0 && int64(sh.DownloadCount) >= maxDL {
		writeError(w, http.StatusGone, "EXPIRED", "batas download link sudah habis", false)
		return
	}
	if sh.CreatedBy == u.UserID {
		writeJSON(w, http.StatusOK, map[string]any{"saved": false, "reason": "owner"})
		return
	}
	if err := s.db.SaveSharedWithMe(r.Context(), u.UserID, sh.ShareID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save share", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true, "share_id": sh.ShareID})
}

func (s *Server) handleListReceivedShares(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	items, err := s.db.ListSharedWithMe(r.Context(), u.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list received shares", true)
		return
	}
	if items == nil {
		items = []db.ReceivedShare{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": items})
}

func (s *Server) handleRemoveReceivedShare(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	shareID := r.PathValue("share_id")
	_ = s.db.RemoveSharedWithMe(r.Context(), u.UserID, shareID)
	w.WriteHeader(http.StatusNoContent)
}
