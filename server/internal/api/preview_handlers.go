package api

import (
	"archive/zip"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"clouddrive/shared/pathsanitize"
)

const (
	maxZipEntriesPreview = 500
	maxZipExtractFiles   = 500
	maxZipExtractBytes   = 200 << 20 // 200 MB
	maxXlsxRows          = 200
	maxXlsxCols          = 30
)

type zipEntryDTO struct {
	Name      string `json:"name"`
	SizeBytes uint64 `json:"size_bytes"`
	IsDir     bool   `json:"is_dir"`
}

func (s *Server) handlePreviewZip(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	f, info, err := s.store.OpenBlob(meta.RelPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "blob missing", false)
		return
	}
	defer f.Close()

	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ZIP", "file bukan arsip ZIP yang valid", false)
		return
	}

	entries := make([]zipEntryDTO, 0, min(len(zr.File), maxZipEntriesPreview))
	for i, zf := range zr.File {
		if i >= maxZipEntriesPreview {
			break
		}
		entries = append(entries, zipEntryDTO{
			Name:      zf.Name,
			SizeBytes: zf.UncompressedSize64,
			IsDir:     zf.FileInfo().IsDir(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries":   entries,
		"total":     len(zr.File),
		"truncated": len(zr.File) > maxZipEntriesPreview,
	})
}

func (s *Server) handleExtractZip(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}

	var req struct {
		DestFolder string `json:"dest_folder"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)

	clientRel := stripScope(u, meta.RelPath)
	destDir := strings.Trim(strings.TrimSpace(req.DestFolder), `/\`)
	if destDir == "" {
		d := filepath.ToSlash(filepath.Dir(filepath.FromSlash(clientRel)))
		if d != "." {
			destDir = d
		}
	}
	if destDir != "" {
		cleanDest, err := pathsanitize.Sanitize(destDir)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
			return
		}
		destDir = cleanDest
	}

	f, info, err := s.store.OpenBlob(meta.RelPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "blob missing", false)
		return
	}
	defer f.Close()

	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ZIP", "file bukan arsip ZIP yang valid", false)
		return
	}

	var totalPlanned int64
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		totalPlanned += int64(zf.UncompressedSize64)
		if totalPlanned > maxZipExtractBytes {
			writeError(w, http.StatusBadRequest, "ZIP_TOO_LARGE", "ukuran isi arsip melebihi batas 200 MB", false)
			return
		}
	}
	if err := s.checkUserQuota(r.Context(), u, totalPlanned); err != nil {
		writeError(w, http.StatusInsufficientStorage, "QUOTA_EXCEEDED", err.Error(), false)
		return
	}

	extracted := 0
	var writtenBytes int64
	for _, zf := range zr.File {
		if extracted >= maxZipExtractFiles {
			break
		}
		if zf.FileInfo().IsDir() {
			continue
		}
		cleanEntry, err := pathsanitize.Sanitize(zf.Name)
		if err != nil || isSystemSecretPath(cleanEntry) {
			continue
		}
		targetClient := cleanEntry
		if destDir != "" {
			targetClient = destDir + "/" + cleanEntry
		}
		scopedTarget, ok := scopePath(u, targetClient)
		if !ok {
			continue
		}
		finalPath := s.uniqueDestPath(r.Context(), scopedTarget)

		rc, err := zf.Open()
		if err != nil {
			continue
		}
		remaining := maxZipExtractBytes - writtenBytes
		if remaining <= 0 {
			_ = rc.Close()
			break
		}
		size, hashHex, wErr := s.store.WriteBlobStream(finalPath, io.LimitReader(rc, remaining+1))
		_ = rc.Close()
		if wErr != nil || size > remaining {
			_ = s.store.DeleteBlob(finalPath)
			break
		}
		if _, err := s.db.UpsertFileTx(r.Context(), finalPath, size, hashHex, 0, dev.ClientID); err != nil {
			_ = s.store.DeleteBlob(finalPath)
			continue
		}
		writtenBytes += size
		extracted++
	}

	s.audit(r, u.UserID, u.Username, "file.extract_zip", clientRel)
	writeJSON(w, http.StatusOK, map[string]any{
		"extracted":   extracted,
		"dest_folder": destDir,
	})
}

func (s *Server) handlePreviewXlsx(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	f, info, err := s.store.OpenBlob(meta.RelPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "blob missing", false)
		return
	}
	defer f.Close()

	rows, sheetName, err := extractXlsxRows(f, info.Size())
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_XLSX", err.Error(), false)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sheet_name": sheetName,
		"rows":       rows,
	})
}

func colRefToIndex(ref string) int {
	idx := 0
	hasAlpha := false
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c >= 'A' && c <= 'Z' {
			hasAlpha = true
			idx = idx*26 + int(c-'A'+1)
		} else if c >= 'a' && c <= 'z' {
			hasAlpha = true
			idx = idx*26 + int(c-'a'+1)
		} else {
			break
		}
	}
	if !hasAlpha {
		return -1
	}
	return idx - 1
}

func extractXlsxRows(r io.ReaderAt, size int64) ([][]string, string, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, "", err
	}

	var sharedStrings []string
	var sheetFile *zip.File
	sheetName := "Sheet1"

	for _, zf := range zr.File {
		switch zf.Name {
		case "xl/sharedStrings.xml":
			rc, err := zf.Open()
			if err != nil {
				continue
			}
			var sst struct {
				Items []struct {
					T string `xml:"t"`
					R []struct {
						T string `xml:"t"`
					} `xml:"r"`
				} `xml:"si"`
			}
			_ = xml.NewDecoder(io.LimitReader(rc, 4<<20)).Decode(&sst)
			_ = rc.Close()
			for _, si := range sst.Items {
				if si.T != "" {
					sharedStrings = append(sharedStrings, si.T)
					continue
				}
				var b strings.Builder
				for _, run := range si.R {
					b.WriteString(run.T)
				}
				sharedStrings = append(sharedStrings, b.String())
			}
		case "xl/worksheets/sheet1.xml":
			sheetFile = zf
		default:
			if sheetFile == nil && strings.HasPrefix(zf.Name, "xl/worksheets/sheet") && strings.HasSuffix(zf.Name, ".xml") {
				sheetFile = zf
			}
		}
	}
	if sheetFile == nil {
		return [][]string{}, sheetName, nil
	}

	rc, err := sheetFile.Open()
	if err != nil {
		return nil, "", err
	}
	defer rc.Close()

	var ws struct {
		SheetData struct {
			Rows []struct {
				Cells []struct {
					Ref  string `xml:"r,attr"`
					Type string `xml:"t,attr"`
					V    string `xml:"v"`
					Is   struct {
						T string `xml:"t"`
					} `xml:"is"`
				} `xml:"c"`
			} `xml:"row"`
		} `xml:"sheetData"`
	}
	if err := xml.NewDecoder(io.LimitReader(rc, 8<<20)).Decode(&ws); err != nil {
		return nil, "", err
	}

	rows := make([][]string, 0, min(len(ws.SheetData.Rows), maxXlsxRows))
	maxColsSeen := 0
	for i, xr := range ws.SheetData.Rows {
		if i >= maxXlsxRows {
			break
		}
		row := make([]string, 0)
		for _, c := range xr.Cells {
			colIdx := colRefToIndex(c.Ref)
			if colIdx < 0 {
				colIdx = len(row)
			}
			if colIdx >= maxXlsxCols {
				continue
			}
			for len(row) <= colIdx {
				row = append(row, "")
			}
			val := c.V
			switch c.Type {
			case "s":
				if idx, err := strconv.Atoi(strings.TrimSpace(c.V)); err == nil && idx >= 0 && idx < len(sharedStrings) {
					val = sharedStrings[idx]
				}
			case "inlineStr":
				val = c.Is.T
			case "b":
				if c.V == "1" {
					val = "TRUE"
				} else {
					val = "FALSE"
				}
			}
			row[colIdx] = val
		}
		if len(row) > maxColsSeen {
			maxColsSeen = len(row)
		}
		rows = append(rows, row)
	}
	for i := range rows {
		for len(rows[i]) < maxColsSeen {
			rows[i] = append(rows[i], "")
		}
	}
	return rows, sheetName, nil
}
