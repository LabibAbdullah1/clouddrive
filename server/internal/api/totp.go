package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func generateTOTPSecret() (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

func computeTOTP(secretBase32 string, counter int64) (string, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secretBase32), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
	if err != nil {
		return "", err
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset])&0x7f)<<24 |
		(uint32(sum[offset+1])&0xff)<<16 |
		(uint32(sum[offset+2])&0xff)<<8 |
		(uint32(sum[offset+3]) & 0xff)
	return fmt.Sprintf("%06d", code%1_000_000), nil
}

// verifyTOTP checks RFC 6238 code within a ±1 step window (30s per step).
func verifyTOTP(secretBase32, code string, now time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	step := now.UTC().Unix() / 30
	for delta := int64(-1); delta <= 1; delta++ {
		want, err := computeTOTP(secretBase32, step+delta)
		if err == nil && hmac.Equal([]byte(want), []byte(code)) {
			return true
		}
	}
	return false
}

func (s *Server) handleTOTPStatus(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	t, err := s.db.GetUserTOTP(r.Context(), u.UserID)
	writeJSON(w, http.StatusOK, map[string]bool{
		"enabled": err == nil && t.Enabled,
	})
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	secret, err := generateTOTPSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to generate secret", true)
		return
	}
	if err := s.db.SaveUserTOTPSecret(r.Context(), u.UserID, secret); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save secret", true)
		return
	}
	label := url.PathEscape("CloudDrive:" + u.Username)
	uri := fmt.Sprintf("otpauth://totp/%s?secret=%s&issuer=CloudDrive", label, secret)
	writeJSON(w, http.StatusOK, map[string]string{
		"secret":      secret,
		"otpauth_uri": uri,
	})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	t, err := s.db.GetUserTOTP(r.Context(), u.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "jalankan setup 2FA terlebih dahulu", false)
		return
	}
	if !verifyTOTP(t.Secret, req.Code, time.Now()) {
		writeError(w, http.StatusUnauthorized, "INVALID_TOTP", "kode 2FA tidak valid", false)
		return
	}
	if err := s.db.SetUserTOTPEnabled(r.Context(), u.UserID, true); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to enable 2FA", true)
		return
	}
	s.audit(r, u.UserID, u.Username, "2fa.enable", "")
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": true})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password salah", false)
		return
	}
	_ = s.db.DeleteUserTOTP(r.Context(), u.UserID)
	s.audit(r, u.UserID, u.Username, "2fa.disable", "")
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": false})
}
