package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const DefaultRepo = "LabibAbdullah1/clouddrive"

type Result struct {
	CurrentVersion string
	LatestVersion  string
	ReleaseURL     string
	HasUpdate      bool
}

func CheckLatest(ctx context.Context, currentVersion, repo string) (Result, error) {
	if repo == "" {
		repo = DefaultRepo
	}
	res := Result{CurrentVersion: currentVersion}
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(c, http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return res, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CloudDrive-Client")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res, nil
	}
	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return res, err
	}
	res.LatestVersion = payload.TagName
	res.ReleaseURL = payload.HTMLURL
	res.HasUpdate = isNewer(payload.TagName, currentVersion)
	return res, nil
}

func parseSemver(v string) [3]int {
	clean := strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(clean, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		num, _, _ := strings.Cut(parts[i], "-")
		out[i], _ = strconv.Atoi(num)
	}
	return out
}

func isNewer(latest, current string) bool {
	if latest == "" {
		return false
	}
	a := parseSemver(latest)
	b := parseSemver(current)
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
