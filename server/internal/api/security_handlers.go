package api

import (
	"net/http"
	"strconv"
	"time"

	"clouddrive/server/internal/db"
)

func (s *Server) audit(r *http.Request, userID, username, action, target string) {
	_ = s.db.WriteAuditLog(r.Context(), db.AuditLog{
		UserID:    userID,
		Username:  username,
		Action:    action,
		Target:    target,
		IPAddress: clientIP(r),
	})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	list, err := s.db.ListUserDevices(r.Context(), u.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list devices", true)
		return
	}
	type devDTO struct {
		ClientID   string     `json:"client_id"`
		DeviceName string     `json:"device_name"`
		CreatedAt  time.Time  `json:"created_at"`
		LastSeenAt *time.Time `json:"last_seen_at,omitempty"`
		IsCurrent  bool       `json:"is_current"`
	}
	out := make([]devDTO, 0, len(list))
	for _, d := range list {
		out = append(out, devDTO{
			ClientID:   d.ClientID,
			DeviceName: d.DeviceName,
			CreatedAt:  d.CreatedAt,
			LastSeenAt: d.LastSeenAt,
			IsCurrent:  d.ClientID == dev.ClientID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (s *Server) handleAdminListAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	logs, err := s.db.ListAuditLogs(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list audit logs", true)
		return
	}
	if logs == nil {
		logs = []db.AuditLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}
