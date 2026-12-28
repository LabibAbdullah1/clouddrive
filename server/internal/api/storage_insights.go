package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type insightFileDTO struct {
	FileID    string `json:"file_id"`
	RelPath   string `json:"rel_path"`
	SizeBytes int64  `json:"size_bytes"`
	Version   int64  `json:"version"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type categoryStatDTO struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Count     int    `json:"count"`
	SizeBytes int64  `json:"size_bytes"`
}

type duplicateGroupDTO struct {
	SHA256      string           `json:"sha256"`
	SizeBytes   int64            `json:"size_bytes"`
	WastedBytes int64            `json:"wasted_bytes"`
	Files       []insightFileDTO `json:"files"`
}

type storageInsightsDTO struct {
	TotalFiles       int                 `json:"total_files"`
	TotalBytes       int64               `json:"total_bytes"`
	TotalWastedBytes int64               `json:"total_wasted_bytes"`
	Breakdown        []categoryStatDTO   `json:"breakdown"`
	LargestFiles     []insightFileDTO    `json:"largest_files"`
	Duplicates       []duplicateGroupDTO `json:"duplicates"`
}

func classifyCategory(relPath string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(relPath)), ".")
	switch ext {
	case "mp4", "webm", "mov", "mkv", "avi":
		return "video"
	case "jpg", "jpeg", "png", "gif", "webp", "bmp", "svg", "heic":
		return "image"
	case "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "csv", "txt", "md", "rtf", "odt":
		return "doc"
	default:
		return "other"
	}
}

func (s *Server) handleStorageInsights(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	allFiles, err := s.db.ListActiveFiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list files", true)
		return
	}

	cats := map[string]*categoryStatDTO{
		"video": {Key: "video", Label: "Video"},
		"image": {Key: "image", Label: "Gambar"},
		"doc":   {Key: "doc", Label: "Dokumen"},
		"other": {Key: "other", Label: "Lainnya"},
	}

	var scoped []insightFileDTO
	byHash := map[string][]insightFileDTO{}
	var totalBytes int64

	for _, f := range allFiles {
		if f.IsDeleted || !inScope(u, f.RelPath) {
			continue
		}
		if filepath.Base(f.RelPath) == ".keep" || isSystemSecretPath(f.RelPath) {
			continue
		}
		dto := insightFileDTO{
			FileID:    f.FileID,
			RelPath:   stripScope(u, f.RelPath),
			SizeBytes: f.SizeBytes,
			Version:   f.Version,
			UpdatedAt: f.UpdatedAt.UTC().Format(time.RFC3339),
		}
		scoped = append(scoped, dto)
		totalBytes += f.SizeBytes

		catKey := classifyCategory(f.RelPath)
		cats[catKey].Count++
		cats[catKey].SizeBytes += f.SizeBytes

		if f.SHA256Hash != "" && f.SizeBytes > 0 {
			byHash[f.SHA256Hash] = append(byHash[f.SHA256Hash], dto)
		}
	}

	sort.Slice(scoped, func(i, j int) bool {
		return scoped[i].SizeBytes > scoped[j].SizeBytes
	})
	largest := scoped
	if len(largest) > 15 {
		largest = largest[:15]
	}

	var dupes []duplicateGroupDTO
	var totalWasted int64
	for hash, list := range byHash {
		if len(list) < 2 {
			continue
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].RelPath < list[j].RelPath
		})
		sz := list[0].SizeBytes
		wasted := sz * int64(len(list)-1)
		totalWasted += wasted
		dupes = append(dupes, duplicateGroupDTO{
			SHA256:      hash,
			SizeBytes:   sz,
			WastedBytes: wasted,
			Files:       list,
		})
	}
	sort.Slice(dupes, func(i, j int) bool {
		return dupes[i].WastedBytes > dupes[j].WastedBytes
	})

	resp := storageInsightsDTO{
		TotalFiles:       len(scoped),
		TotalBytes:       totalBytes,
		TotalWastedBytes: totalWasted,
		Breakdown: []categoryStatDTO{
			*cats["video"],
			*cats["image"],
			*cats["doc"],
			*cats["other"],
		},
		LargestFiles: largest,
		Duplicates:   dupes,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
