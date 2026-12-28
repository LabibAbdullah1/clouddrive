package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const defaultClientRepo = "LabibAbdullah1/clouddrive"

type clientReleaseInfo struct {
	Version       string `json:"version"`
	ReleaseURL    string `json:"release_url"`
	InstallerURL  string `json:"installer_url"`
	InstallerName string `json:"installer_name"`
	InstallerSize int64  `json:"installer_size"`
}

var (
	clientReleaseMu      sync.Mutex
	clientReleaseCache   clientReleaseInfo
	clientReleaseFetched time.Time
	clientReleaseTTL     = 30 * time.Minute
	githubReleaseAPIURL  = "" // override in tests
)

func resolveClientReleaseInfo(ctx context.Context) clientReleaseInfo {
	repo := strings.TrimSpace(os.Getenv("CLOUDDRIVE_CLIENT_REPO"))
	if repo == "" {
		repo = defaultClientRepo
	}
	fallbackURL := strings.TrimSpace(os.Getenv("CLOUDDRIVE_CLIENT_DOWNLOAD_URL"))
	if fallbackURL == "" {
		fallbackURL = "https://github.com/" + repo + "/releases/latest"
	}

	clientReleaseMu.Lock()
	if !clientReleaseFetched.IsZero() && time.Since(clientReleaseFetched) < clientReleaseTTL {
		cached := clientReleaseCache
		clientReleaseMu.Unlock()
		return cached
	}
	clientReleaseMu.Unlock()

	fallback := clientReleaseInfo{
		Version:       "",
		ReleaseURL:    fallbackURL,
		InstallerURL:  fallbackURL,
		InstallerName: "CloudDrive-Setup.exe",
	}

	apiURL := githubReleaseAPIURL
	if apiURL == "" {
		apiURL = "https://api.github.com/repos/" + repo + "/releases/latest"
	}
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return fallback
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CloudDrive-Server")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fallback
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fallback
	}

	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return fallback
	}

	info := clientReleaseInfo{
		Version:       payload.TagName,
		ReleaseURL:    payload.HTMLURL,
		InstallerURL:  payload.HTMLURL,
		InstallerName: "CloudDrive-Setup.exe",
	}
	if info.ReleaseURL == "" {
		info.ReleaseURL = fallbackURL
		info.InstallerURL = fallbackURL
	}
	for _, a := range payload.Assets {
		lower := strings.ToLower(a.Name)
		if strings.HasSuffix(lower, ".exe") && strings.Contains(lower, "setup") {
			info.InstallerURL = a.BrowserDownloadURL
			info.InstallerName = a.Name
			info.InstallerSize = a.Size
			break
		}
	}

	clientReleaseMu.Lock()
	clientReleaseCache = info
	clientReleaseFetched = time.Now()
	clientReleaseMu.Unlock()
	return info
}

func (s *Server) handleClientLatest(w http.ResponseWriter, r *http.Request) {
	info := resolveClientReleaseInfo(r.Context())
	writeJSON(w, http.StatusOK, info)
}
