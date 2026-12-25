package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"clouddrive/server/internal/db"
	"clouddrive/server/internal/storage"
	"clouddrive/shared/contract"
	"golang.org/x/crypto/bcrypt"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func setupTestAPI(t *testing.T, loginLimit int) (*httptest.Server, *db.Store) {
	t.Helper()
	tmp := t.TempDir()
	database, err := db.Open(filepath.Join(tmp, "cd.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	blobs := storage.NewLocalStore(filepath.Join(tmp, "storage"))
	if err := blobs.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}

	pwHash, err := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	if _, err := database.CreateUser(context.Background(), "admin", string(pwHash)); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	cfg := DefaultConfig()
	cfg.DefaultChunkBytes = 10
	cfg.MaxChunkBytes = 10
	cfg.LoginRatePerMinute = loginLimit

	srv := NewServer(database, blobs, cfg)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, database
}

func TestEndToEndLifecycle(t *testing.T) {
	ts, _ := setupTestAPI(t, 20)
	client := ts.Client()

	// 1. Readyz
	resp, err := client.Get(ts.URL + "/readyz")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz failed: resp=%v err=%v", resp, err)
	}
	_ = resp.Body.Close()

	// 2. Login
	loginBody := []byte(`{"username":"admin","password":"secret123","client_id":"pc-1","device_name":"Win11"}`)
	resp, err = client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: resp=%v err=%v", resp, err)
	}
	var loginRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginRes)
	_ = resp.Body.Close()
	if loginRes.AccessToken == "" {
		t.Fatal("empty access_token")
	}

	doReq := func(method, path string, body io.Reader, headers map[string]string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, ts.URL+path, body)
		req.Header.Set("Authorization", "Bearer "+loginRes.AccessToken)
		req.Header.Set("X-Client-ID", "pc-1")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return r
	}

	// 3. Upload init (3 chunks of 10/10/5 bytes = 25 bytes)
	payload := []byte("0123456789abcdefghijHELLO")
	initReq, _ := json.Marshal(contract.UploadInitRequest{
		RelPath:        "docs/sample.txt",
		ExpectedSize:   int64(len(payload)),
		ExpectedSHA256: sha256Hex(payload),
		BaseVersion:    0,
		ChunkSize:      10,
	})
	resp = doReq(http.MethodPost, "/api/v1/upload/init", bytes.NewReader(initReq), map[string]string{
		"Content-Type":    "application/json",
		"Idempotency-Key": "idem-upload-1",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload init status=%d", resp.StatusCode)
	}
	var initRes contract.UploadInitResponse
	_ = json.NewDecoder(resp.Body).Decode(&initRes)
	_ = resp.Body.Close()
	if initRes.TotalChunks != 3 {
		t.Fatalf("expected 3 chunks, got %d", initRes.TotalChunks)
	}

	// 4. Reject bad chunk checksum, then upload valid chunks
	bad := doReq(http.MethodPut, fmt.Sprintf("/api/v1/upload/chunk/%s?index=0", initRes.UploadID),
		bytes.NewReader(payload[:10]), map[string]string{"X-Chunk-SHA256": "deadbeef"})
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on bad checksum, got %d", bad.StatusCode)
	}
	_ = bad.Body.Close()

	parts := [][]byte{payload[:10], payload[10:20], payload[20:]}
	for i, part := range parts {
		cr := doReq(http.MethodPut, fmt.Sprintf("/api/v1/upload/chunk/%s?index=%d", initRes.UploadID, i),
			bytes.NewReader(part), map[string]string{"X-Chunk-SHA256": sha256Hex(part)})
		if cr.StatusCode != http.StatusOK {
			t.Fatalf("chunk %d status=%d", i, cr.StatusCode)
		}
		_ = cr.Body.Close()
	}

	// 5. Status check before complete
	sr := doReq(http.MethodGet, "/api/v1/upload/status/"+initRes.UploadID, nil, nil)
	var stRes contract.UploadStatusResponse
	_ = json.NewDecoder(sr.Body).Decode(&stRes)
	_ = sr.Body.Close()
	if len(stRes.ReceivedChunks) != 3 {
		t.Fatalf("expected 3 received chunks, got %v", stRes.ReceivedChunks)
	}

	// 6. Complete upload
	compReq, _ := json.Marshal(contract.UploadCompleteRequest{UploadID: initRes.UploadID})
	compResp := doReq(http.MethodPost, "/api/v1/upload/complete", bytes.NewReader(compReq), map[string]string{"Content-Type": "application/json"})
	if compResp.StatusCode != http.StatusOK {
		t.Fatalf("complete status=%d", compResp.StatusCode)
	}
	var compRes contract.UploadCompleteResponse
	_ = json.NewDecoder(compResp.Body).Decode(&compRes)
	_ = compResp.Body.Close()
	if compRes.Version != 1 || compRes.SHA256Hash != sha256Hex(payload) {
		t.Fatalf("unexpected complete response: %+v", compRes)
	}

	// 7. Instant dedup on same hash & path
	dedupResp := doReq(http.MethodPost, "/api/v1/upload/init", bytes.NewReader(initReq), map[string]string{"Content-Type": "application/json"})
	var dedupRes contract.UploadInitResponse
	_ = json.NewDecoder(dedupResp.Body).Decode(&dedupRes)
	_ = dedupResp.Body.Close()
	if dedupRes.Status != "already_exists" {
		t.Fatalf("expected already_exists, got %+v", dedupRes)
	}

	// 8. Range download (206 Partial Content)
	dlResp := doReq(http.MethodGet, "/api/v1/files/download?file_id="+compRes.FileID, nil, map[string]string{"Range": "bytes=20-24"})
	if dlResp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d", dlResp.StatusCode)
	}
	rangeData, _ := io.ReadAll(dlResp.Body)
	_ = dlResp.Body.Close()
	if string(rangeData) != "HELLO" {
		t.Fatalf("unexpected range data: %q", rangeData)
	}

	// 9. Rename + conflict check
	renReq, _ := json.Marshal(contract.RenameRequest{FileID: compRes.FileID, NewRelPath: "archive/sample.txt", BaseVersion: 1})
	renResp := doReq(http.MethodPost, "/api/v1/files/rename", bytes.NewReader(renReq), map[string]string{"Content-Type": "application/json"})
	if renResp.StatusCode != http.StatusOK {
		t.Fatalf("rename status=%d", renResp.StatusCode)
	}
	_ = renResp.Body.Close()

	// Stale rename -> 409
	renStale := doReq(http.MethodPost, "/api/v1/files/rename", bytes.NewReader(renReq), map[string]string{"Content-Type": "application/json"})
	if renStale.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d", renStale.StatusCode)
	}
	_ = renStale.Body.Close()

	// 10. Soft delete & restore
	delResp := doReq(http.MethodDelete, "/api/v1/files/"+compRes.FileID+"?base_version=2", nil, nil)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete status=%d", delResp.StatusCode)
	}
	_ = delResp.Body.Close()

	resResp := doReq(http.MethodPost, "/api/v1/files/"+compRes.FileID+"/restore", nil, nil)
	if resResp.StatusCode != http.StatusOK {
		t.Fatalf("restore status=%d", resResp.StatusCode)
	}
	_ = resResp.Body.Close()

	// 11. Manifest cursor contains all 4 events (upsert, rename, delete, restore)
	manResp := doReq(http.MethodGet, "/api/v1/sync/manifest?cursor=0&limit=10", nil, nil)
	var man contract.ManifestResponse
	_ = json.NewDecoder(manResp.Body).Decode(&man)
	_ = manResp.Body.Close()
	if len(man.Events) != 4 || man.NextCursor != 4 {
		t.Fatalf("unexpected manifest: %+v", man)
	}

	// 12. Logout revokes device token
	outResp := doReq(http.MethodPost, "/api/v1/auth/logout", nil, nil)
	if outResp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status=%d", outResp.StatusCode)
	}
	_ = outResp.Body.Close()

	afterRevoke := doReq(http.MethodGet, "/api/v1/sync/manifest?cursor=0", nil, nil)
	if afterRevoke.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", afterRevoke.StatusCode)
	}
	_ = afterRevoke.Body.Close()
}

func TestLoginRateLimit(t *testing.T) {
	ts, _ := setupTestAPI(t, 2)
	body := []byte(`{"username":"admin","password":"wrong","client_id":"pc-x"}`)
	for i := 0; i < 2; i++ {
		r, err := ts.Client().Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, r.StatusCode)
		}
	}
	r, err := ts.Client().Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limit, got %d", r.StatusCode)
	}
}

func TestWebCRUDQuotaAndShareLinks(t *testing.T) {
	ts, _ := setupTestAPI(t, 20)
	client := ts.Client()

	// Login
	loginBody := []byte(`{"username":"admin","password":"secret123","client_id":"web-1","device_name":"Browser"}`)
	resp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: resp=%v err=%v", resp, err)
	}
	var loginRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginRes)
	_ = resp.Body.Close()

	doAuth := func(method, path string, body io.Reader, ctype string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, ts.URL+path, body)
		req.Header.Set("Authorization", "Bearer "+loginRes.AccessToken)
		req.Header.Set("X-Client-ID", "web-1")
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return r
	}

	// 1. Quota returns real disk bytes
	qr := doAuth(http.MethodGet, "/api/v1/storage/quota", nil, "")
	if qr.StatusCode != http.StatusOK {
		t.Fatalf("quota status=%d", qr.StatusCode)
	}
	var q struct {
		TotalBytes uint64 `json:"total_bytes"`
		FreeBytes  uint64 `json:"free_bytes"`
	}
	_ = json.NewDecoder(qr.Body).Decode(&q)
	_ = qr.Body.Close()
	if q.TotalBytes == 0 {
		t.Fatal("expected non-zero total_bytes from quota endpoint")
	}

	// 2. Multipart web upload
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("path", "docs")
	fw, _ := mw.CreateFormFile("file", "shared.txt")
	_, _ = fw.Write([]byte("halo share"))
	_ = mw.Close()

	ur := doAuth(http.MethodPost, "/api/v1/files/upload", &buf, mw.FormDataContentType())
	if ur.StatusCode != http.StatusOK {
		t.Fatalf("web upload status=%d", ur.StatusCode)
	}
	var up struct {
		FileID string `json:"file_id"`
	}
	_ = json.NewDecoder(ur.Body).Decode(&up)
	_ = ur.Body.Close()

	// 3. Create public share link (no password)
	shBody := []byte(fmt.Sprintf(`{"file_id":"%s","expires_in_hours":24}`, up.FileID))
	sr := doAuth(http.MethodPost, "/api/v1/shares", bytes.NewReader(shBody), "application/json")
	if sr.StatusCode != http.StatusCreated {
		t.Fatalf("create share status=%d", sr.StatusCode)
	}
	var shRes struct {
		ShareID   string `json:"share_id"`
		SharePath string `json:"share_path"`
	}
	_ = json.NewDecoder(sr.Body).Decode(&shRes)
	_ = sr.Body.Close()

	shBase, shQuery, _ := strings.Cut(shRes.SharePath, "?")

	// Public download works without auth when signed
	dl, err := client.Get(ts.URL + shBase + "/download?" + shQuery)
	if err != nil || dl.StatusCode != http.StatusOK {
		t.Fatalf("public share download failed: resp=%v err=%v", dl, err)
	}
	dlData, _ := io.ReadAll(dl.Body)
	_ = dl.Body.Close()
	if string(dlData) != "halo share" {
		t.Fatalf("unexpected share content: %q", dlData)
	}

	// 4. Create password-protected share link
	shPwBody := []byte(fmt.Sprintf(`{"file_id":"%s","expires_in_hours":24,"password":"rahasia"}`, up.FileID))
	sr2 := doAuth(http.MethodPost, "/api/v1/shares", bytes.NewReader(shPwBody), "application/json")
	var shPwRes struct {
		ShareID   string `json:"share_id"`
		SharePath string `json:"share_path"`
	}
	_ = json.NewDecoder(sr2.Body).Decode(&shPwRes)
	_ = sr2.Body.Close()
	shPwBase, shPwQuery, _ := strings.Cut(shPwRes.SharePath, "?")

	// Direct download without password rejected with 401
	unauthDL, _ := client.Get(ts.URL + shPwBase + "/download?" + shPwQuery)
	_ = unauthDL.Body.Close()
	if unauthDL.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for protected share, got %d", unauthDL.StatusCode)
	}

	// Unlock with valid password sets HttpOnly session cookie (invalidated when password changes)
	noRedirClient := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	form := url.Values{"password": {"rahasia"}}
	okUnlock, _ := noRedirClient.Post(ts.URL+shPwBase+"/unlock?"+shPwQuery, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	_ = okUnlock.Body.Close()
	if okUnlock.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after unlock, got %d", okUnlock.StatusCode)
	}
	var authCookie *http.Cookie
	for _, ck := range okUnlock.Cookies() {
		if strings.HasPrefix(ck.Name, "cd_sh_") && ck.HttpOnly {
			authCookie = ck
		}
	}
	if authCookie == nil {
		t.Fatal("expected HttpOnly share session cookie after unlock")
	}

	// Using the unlocked cookie allows downloading the protected file
	dlReq, _ := http.NewRequest(http.MethodGet, ts.URL+shPwBase+"/download?"+shPwQuery, nil)
	dlReq.AddCookie(authCookie)
	okDL, _ := client.Do(dlReq)
	unlockBytes, _ := io.ReadAll(okDL.Body)
	_ = okDL.Body.Close()
	if okDL.StatusCode != http.StatusOK || string(unlockBytes) != "halo share" {
		t.Fatalf("unlocked download failed: status=%d body=%q", okDL.StatusCode, unlockBytes)
	}

	// Admin changes password -> old session cookie is immediately invalidated!
	patchResp := doAuth(http.MethodPatch, "/api/v1/shares/"+shPwRes.ShareID, bytes.NewReader([]byte(`{"permission":"viewer","password":"baru"}`)), "application/json")
	_ = patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusNoContent {
		t.Fatalf("patch share status=%d", patchResp.StatusCode)
	}
	staleReq, _ := http.NewRequest(http.MethodGet, ts.URL+shPwBase+"/download?"+shPwQuery, nil)
	staleReq.AddCookie(authCookie)
	staleResp, _ := client.Do(staleReq)
	_ = staleResp.Body.Close()
	if staleResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected old cookie invalidated (401) after password change, got %d", staleResp.StatusCode)
	}

	// Editor share allows creating subfolder/file & editing content inside shared folder
	edBody := []byte(`{"folder_path":"docs","expires_in_hours":24,"permission":"editor"}`)
	esr := doAuth(http.MethodPost, "/api/v1/shares", bytes.NewReader(edBody), "application/json")
	var eShRes struct {
		SharePath string `json:"share_path"`
	}
	_ = json.NewDecoder(esr.Body).Decode(&eShRes)
	_ = esr.Body.Close()
	eBase, eQuery, _ := strings.Cut(eShRes.SharePath, "?")

	ecResp, _ := client.Post(ts.URL+eBase+"/create?"+eQuery, "application/json", bytes.NewReader([]byte(`{"rel_path":"sub/hello.txt","content":"v1"}`)))
	var ecOut struct {
		FileID  string `json:"file_id"`
		Version int64  `json:"version"`
	}
	_ = json.NewDecoder(ecResp.Body).Decode(&ecOut)
	_ = ecResp.Body.Close()
	if ecResp.StatusCode != http.StatusCreated {
		t.Fatalf("editor create failed: status=%d", ecResp.StatusCode)
	}
	putEd, _ := http.NewRequest(http.MethodPut, ts.URL+eBase+"/content?"+eQuery, bytes.NewReader([]byte(fmt.Sprintf(`{"file_id":"%s","content":"v2","base_version":%d}`, ecOut.FileID, ecOut.Version))))
	putEd.Header.Set("Content-Type", "application/json")
	putEdResp, _ := client.Do(putEd)
	_ = putEdResp.Body.Close()
	if putEdResp.StatusCode != http.StatusOK {
		t.Fatalf("editor save failed: status=%d", putEdResp.StatusCode)
	}

	// Verify rendered share portal HTML does NOT HTML-escape "&sig=" inside JS CFG
	pageResp, err := client.Get(ts.URL + eBase + "?" + eQuery)
	if err != nil || pageResp.StatusCode != http.StatusOK {
		t.Fatalf("share portal page failed: resp=%v err=%v", pageResp, err)
	}
	pageBytes, _ := io.ReadAll(pageResp.Body)
	_ = pageResp.Body.Close()
	if bytes.Contains(pageBytes, []byte("&amp;sig=")) {
		t.Fatal("regression: share portal JS CFG escaped '&sig=' into '&amp;sig='")
	}
	// Verify /data endpoint succeeds with the exact query string
	dataResp, err := client.Get(ts.URL + eBase + "/data?" + eQuery)
	if err != nil || dataResp.StatusCode != http.StatusOK {
		t.Fatalf("share /data failed: resp=%v err=%v", dataResp, err)
	}
	_ = dataResp.Body.Close()

	// Editor can soft-delete file inside shared folder (moves to trash, recoverable)
	edDelReq, _ := http.NewRequest(http.MethodDelete, ts.URL+eBase+"/delete?"+eQuery+"&file_id="+ecOut.FileID, nil)
	edDelResp, err := client.Do(edDelReq)
	_ = edDelResp.Body.Close()
	if err != nil || edDelResp.StatusCode != http.StatusOK {
		t.Fatalf("editor delete failed: resp=%v err=%v", edDelResp, err)
	}

	// 4b. Tampered / unsigned share link is rejected with 403 Forbidden
	unsignedPath, _, _ := strings.Cut(shRes.SharePath, "?")
	forged, _ := client.Get(ts.URL + unsignedPath + "/download")
	_ = forged.Body.Close()
	if forged.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for unsigned share link, got %d", forged.StatusCode)
	}

	// 4c. Folder share link (signed) -> download .zip + block IDOR outside folder
	fShBody := []byte(`{"folder_path":"docs","expires_in_hours":24}`)
	fsr := doAuth(http.MethodPost, "/api/v1/shares", bytes.NewReader(fShBody), "application/json")
	if fsr.StatusCode != http.StatusCreated {
		t.Fatalf("create folder share status=%d", fsr.StatusCode)
	}
	var fShRes struct {
		SharePath string `json:"share_path"`
	}
	_ = json.NewDecoder(fsr.Body).Decode(&fShRes)
	_ = fsr.Body.Close()

	zipPath, zipQuery, _ := strings.Cut(fShRes.SharePath, "?")
	zipResp, err := client.Get(ts.URL + zipPath + "/zip?" + zipQuery)
	if err != nil || zipResp.StatusCode != http.StatusOK {
		t.Fatalf("folder zip failed: resp=%v err=%v", zipResp, err)
	}
	_ = zipResp.Body.Close()

	// Upload file outside docs/ and verify folder share refuses it (IDOR guard)
	var otherBuf bytes.Buffer
	omw := multipart.NewWriter(&otherBuf)
	_ = omw.WriteField("path", "private")
	ofw, _ := omw.CreateFormFile("file", "secret.txt")
	_, _ = ofw.Write([]byte("top secret"))
	_ = omw.Close()
	our := doAuth(http.MethodPost, "/api/v1/files/upload", &otherBuf, omw.FormDataContentType())
	var oup struct {
		FileID string `json:"file_id"`
	}
	_ = json.NewDecoder(our.Body).Decode(&oup)
	_ = our.Body.Close()

	idorResp, _ := client.Get(ts.URL + zipPath + "/download?" + zipQuery + "&file_id=" + oup.FileID)
	_ = idorResp.Body.Close()
	if idorResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 IDOR guard on folder share, got %d", idorResp.StatusCode)
	}

	// Viewer share CANNOT delete (403 Forbidden)
	vDelReq, _ := http.NewRequest(http.MethodDelete, ts.URL+zipPath+"/delete?"+zipQuery+"&file_id="+up.FileID, nil)
	vDelResp, _ := client.Do(vDelReq)
	_ = vDelResp.Body.Close()
	if vDelResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when viewer tries to delete, got %d", vDelResp.StatusCode)
	}

	// 4d. Folder share with allow_upload=false rejects public upload (403)
	makeUploadBody := func(name, content string) (*bytes.Buffer, string) {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		part, _ := w.CreateFormFile("file", name)
		_, _ = part.Write([]byte(content))
		_ = w.Close()
		return &b, w.FormDataContentType()
	}
	bDeny, ctDeny := makeUploadBody("drop.txt", "denied")
	denyReq, _ := http.NewRequest(http.MethodPost, ts.URL+zipPath+"/upload?"+zipQuery, bDeny)
	denyReq.Header.Set("Content-Type", ctDeny)
	denyResp, _ := client.Do(denyReq)
	_ = denyResp.Body.Close()
	if denyResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when allow_upload=false, got %d", denyResp.StatusCode)
	}

	// 4e. Folder share with allow_upload=true accepts upload and avoids overwrite (drop (1).txt)
	dropBody := []byte(`{"folder_path":"docs","expires_in_hours":24,"allow_upload":true}`)
	dsr := doAuth(http.MethodPost, "/api/v1/shares", bytes.NewReader(dropBody), "application/json")
	var dShRes struct {
		SharePath string `json:"share_path"`
	}
	_ = json.NewDecoder(dsr.Body).Decode(&dShRes)
	_ = dsr.Body.Close()
	dBase, dQuery, _ := strings.Cut(dShRes.SharePath, "?")

	for i := 0; i < 2; i++ {
		ub, uct := makeUploadBody("drop.txt", fmt.Sprintf("payload-%d", i))
		ureq, _ := http.NewRequest(http.MethodPost, ts.URL+dBase+"/upload?"+dQuery, ub)
		ureq.Header.Set("Content-Type", uct)
		ureq.Header.Set("Accept", "application/json")
		uresp, err := client.Do(ureq)
		if err != nil || uresp.StatusCode != http.StatusCreated {
			t.Fatalf("public drop upload %d failed: resp=%v err=%v", i, uresp, err)
		}
		var out struct {
			RelPath string `json:"rel_path"`
		}
		_ = json.NewDecoder(uresp.Body).Decode(&out)
		_ = uresp.Body.Close()
		if i == 0 && out.RelPath != "drop.txt" {
			t.Fatalf("expected drop.txt, got %q", out.RelPath)
		}
		if i == 1 && out.RelPath != "drop (1).txt" {
			t.Fatalf("expected anti-overwrite drop (1).txt, got %q", out.RelPath)
		}
	}

	// 5. Revoke share -> 404
	rev := doAuth(http.MethodDelete, "/api/v1/shares/"+shRes.ShareID, nil, "")
	_ = rev.Body.Close()
	afterRev, _ := client.Get(ts.URL + shBase + "/download?" + shQuery)
	_ = afterRev.Body.Close()
	if afterRev.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after revoke, got %d", afterRev.StatusCode)
	}

	// 6. Delete -> Trash -> Purge
	del := doAuth(http.MethodDelete, "/api/v1/files/"+up.FileID+"?base_version=1", nil, "")
	_ = del.Body.Close()
	purge := doAuth(http.MethodDelete, "/api/v1/files/"+up.FileID+"/purge", nil, "")
	_ = purge.Body.Close()
	if purge.StatusCode != http.StatusNoContent {
		t.Fatalf("purge status=%d", purge.StatusCode)
	}
}

func TestRealClientIPAndShareBruteForceLockout(t *testing.T) {
	// Spoofed X-Forwarded-For from non-loopback peer is ignored
	reqExt := httptest.NewRequest(http.MethodGet, "/", nil)
	reqExt.RemoteAddr = "203.0.113.9:12345"
	reqExt.Header.Set("X-Forwarded-For", "198.51.100.1")
	if got := RealClientIP(reqExt); got != "203.0.113.9" {
		t.Fatalf("expected peer IP 203.0.113.9, got %q", got)
	}

	// Loopback reverse proxy trusts first X-Forwarded-For IP
	reqProxy := httptest.NewRequest(http.MethodGet, "/", nil)
	reqProxy.RemoteAddr = "127.0.0.1:54321"
	reqProxy.Header.Set("X-Forwarded-For", "198.51.100.42, 127.0.0.1")
	if got := RealClientIP(reqProxy); got != "198.51.100.42" {
		t.Fatalf("expected forwarded IP 198.51.100.42, got %q", got)
	}

	// Progressive login lockout clears on success and triggers Retry-After on brute force
	rl := newProgressiveLimiter(2, time.Minute, true)
	rl.recordFailure("ip1")
	if ok, _ := rl.check("ip1"); !ok {
		t.Fatal("should still be allowed after 1 failure")
	}
	rl.recordFailure("ip1")
	if ok, retry := rl.check("ip1"); ok || retry < 1 {
		t.Fatalf("expected lockout with retry>=1, got ok=%v retry=%d", ok, retry)
	}
	rl.reset("ip1")
	if ok, _ := rl.check("ip1"); !ok {
		t.Fatal("expected reset to clear lockout")
	}

	// Only CloudDrive internal system files are hidden; user files (.env, config.json, keys) stay visible.
	secrets := []string{
		".share_secret",
		"clouddrive.db",
		"sub/clouddrive.db-wal",
		".clouddrive-state.db",
		"server.log",
	}
	for _, p := range secrets {
		if !isSystemSecretPath(p) {
			t.Errorf("expected %q to be blocked as CloudDrive system file", p)
		}
	}
	allowed := []string{
		"docs/report.pdf",
		".env",
		".env.production",
		"config.json",
		"certs/server.key",
		"certs/ca.pem",
	}
	for _, p := range allowed {
		if isSystemSecretPath(p) {
			t.Errorf("expected user file %q to be visible/allowed", p)
		}
	}
}

func TestWebCreateEditAndDocxPreview(t *testing.T) {
	ts, _ := setupTestAPI(t, 20)
	client := ts.Client()

	loginBody := []byte(`{"username":"admin","password":"secret123","client_id":"web-ed","device_name":"Browser"}`)
	resp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: resp=%v err=%v", resp, err)
	}
	var loginRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginRes)
	_ = resp.Body.Close()

	doAuth := func(method, path string, body io.Reader, ctype string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, ts.URL+path, body)
		req.Header.Set("Authorization", "Bearer "+loginRes.AccessToken)
		req.Header.Set("X-Client-ID", "web-ed")
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return r
	}

	// 1. User can create & edit .env directly from web
	cr := doAuth(http.MethodPost, "/api/v1/files/create", bytes.NewReader([]byte(`{"rel_path":".env","content":"APP_ENV=local"}`)), "application/json")
	if cr.StatusCode != http.StatusCreated {
		t.Fatalf("create .env status=%d", cr.StatusCode)
	}
	var created struct {
		FileID  string `json:"file_id"`
		Version int64  `json:"version"`
	}
	_ = json.NewDecoder(cr.Body).Decode(&created)
	_ = cr.Body.Close()

	sv := doAuth(http.MethodPut, "/api/v1/files/"+created.FileID+"/content", bytes.NewReader([]byte(`{"content":"APP_ENV=prod","base_version":1}`)), "application/json")
	if sv.StatusCode != http.StatusOK {
		t.Fatalf("save content status=%d", sv.StatusCode)
	}
	_ = sv.Body.Close()

	dl := doAuth(http.MethodGet, "/api/v1/files/download?file_id="+created.FileID+"&inline=1", nil, "")
	got, _ := io.ReadAll(dl.Body)
	_ = dl.Body.Close()
	if string(got) != "APP_ENV=prod" {
		t.Fatalf("unexpected edited content: %q", got)
	}

	// 2. Upload minimal .docx and verify read-only text preview
	var docxBuf bytes.Buffer
	zw := zip.NewWriter(&docxBuf)
	wf, _ := zw.Create("word/document.xml")
	_, _ = wf.Write([]byte(`<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Halo CloudDrive Word</w:t></w:r></w:p></w:body></w:document>`))
	_ = zw.Close()

	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, _ := mw.CreateFormFile("file", "sample.docx")
	_, _ = fw.Write(docxBuf.Bytes())
	_ = mw.Close()

	ur := doAuth(http.MethodPost, "/api/v1/files/upload", &mp, mw.FormDataContentType())
	var up struct {
		FileID string `json:"file_id"`
	}
	_ = json.NewDecoder(ur.Body).Decode(&up)
	_ = ur.Body.Close()

	pr := doAuth(http.MethodGet, "/api/v1/files/"+up.FileID+"/preview-docx", nil, "")
	if pr.StatusCode != http.StatusOK {
		t.Fatalf("preview-docx status=%d", pr.StatusCode)
	}
	var pv struct {
		Text string `json:"text"`
	}
	_ = json.NewDecoder(pr.Body).Decode(&pv)
	_ = pr.Body.Close()
	if pv.Text != "Halo CloudDrive Word" {
		t.Fatalf("unexpected docx preview text: %q", pv.Text)
	}
}
