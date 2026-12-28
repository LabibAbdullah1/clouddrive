package syncer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"clouddrive/client/internal/api"
	"clouddrive/client/internal/db"
	"clouddrive/client/internal/uploader"
	"clouddrive/client/internal/watcher"
	"clouddrive/shared/contract"
	"clouddrive/shared/pathsanitize"
)

var (
	ErrSafetyGuardTriggered     = errors.New("mass-delete safety guard triggered")
	ErrMassUploadGuardTriggered = errors.New("mass-upload safety guard triggered")
)

type Config struct {
	ClientID         string
	SyncDir          string
	ChunkSize        int64
	MaxDeletePercent int
	MaxDeleteCount   int
	MaxUploadCount   int
}

type Report struct {
	Pulled    int
	Uploaded  int
	Renamed   int
	Deleted   int
	Conflicts int
}

type Engine struct {
	cfg    Config
	api    *api.Client
	store  *db.Store
	ignore *watcher.IgnoreMatcher
}

func NewEngine(cfg Config, apiClient *api.Client, store *db.Store, ignore *watcher.IgnoreMatcher) *Engine {
	if cfg.ChunkSize <= 0 {
		cfg.ChunkSize = uploader.DefaultChunkSize
	}
	if cfg.MaxDeletePercent <= 0 {
		cfg.MaxDeletePercent = 20
	}
	if cfg.MaxDeleteCount <= 0 {
		cfg.MaxDeleteCount = 100
	}
	if cfg.MaxUploadCount <= 0 {
		cfg.MaxUploadCount = 5000
	}
	if ignore == nil {
		ignore = watcher.DefaultIgnoreMatcher()
	}
	return &Engine{
		cfg:    cfg,
		api:    apiClient,
		store:  store,
		ignore: ignore,
	}
}

func (e *Engine) SyncOnce(ctx context.Context) (Report, error) {
	var rep Report
	if err := e.pull(ctx, &rep); err != nil {
		return rep, err
	}
	if err := e.push(ctx, &rep); err != nil {
		return rep, err
	}
	return rep, nil
}

func (e *Engine) pull(ctx context.Context, rep *Report) error {
	cursor, err := e.store.GetCursor(ctx)
	if err != nil {
		return err
	}

	for {
		man, err := e.api.Manifest(ctx, cursor, 200)
		if err != nil {
			return err
		}

		for _, ev := range man.Events {
			cleanPath, err := pathsanitize.Sanitize(ev.RelPath)
			if err != nil {
				cursor = ev.Seq
				continue
			}

			// Echo suppression: skip events originated by this device.
			if ev.OriginClientID == e.cfg.ClientID {
				cursor = ev.Seq
				continue
			}

			// Never download server .keep markers or ignored/internal files to the local sync folder.
			if strings.EqualFold(filepath.Base(filepath.FromSlash(cleanPath)), ".keep") {
				if ev.EventType == contract.EventUpsert || ev.EventType == contract.EventRename {
					localPath := filepath.Join(e.cfg.SyncDir, filepath.FromSlash(cleanPath))
					_ = os.MkdirAll(filepath.Dir(localPath), 0o755)
				}
				cursor = ev.Seq
				if err := e.store.SetCursor(ctx, cursor); err != nil {
					return err
				}
				continue
			}
			if e.ignore.ShouldIgnore(cleanPath) {
				cursor = ev.Seq
				if err := e.store.SetCursor(ctx, cursor); err != nil {
					return err
				}
				continue
			}

			switch ev.EventType {
			case contract.EventUpsert:
				if err := e.applyRemoteUpsert(ctx, ev, cleanPath, rep); err != nil {
					return err
				}
			case contract.EventRename:
				if err := e.applyRemoteRename(ctx, ev, cleanPath, rep); err != nil {
					return err
				}
			case contract.EventDelete:
				if err := e.applyRemoteDelete(ctx, ev, cleanPath); err != nil {
					return err
				}
			}

			cursor = ev.Seq
			if err := e.store.SetCursor(ctx, cursor); err != nil {
				return err
			}
		}

		if man.NextCursor > cursor {
			cursor = man.NextCursor
			if err := e.store.SetCursor(ctx, cursor); err != nil {
				return err
			}
		}
		if !man.HasMore {
			break
		}
	}
	return nil
}

func (e *Engine) applyRemoteUpsert(ctx context.Context, ev contract.ManifestEvent, relPath string, rep *Report) error {
	localPath := filepath.Join(e.cfg.SyncDir, filepath.FromSlash(relPath))
	state, stateErr := e.store.GetSyncState(ctx, relPath)

	// Echo suppression by hash.
	if stateErr == nil && state.LastSyncedHash == ev.SHA256Hash {
		state.RemoteVersion = ev.Version
		state.FileID = ev.FileID
		return e.store.UpsertSyncState(ctx, state)
	}

	// 3-way conflict check: local file exists AND differs from both last_synced_hash and remote hash.
	if info, err := os.Stat(localPath); err == nil && !info.IsDir() {
		_, localHash, hErr := uploader.HashFile(localPath)
		if hErr == nil && localHash != ev.SHA256Hash {
			isLocalDirty := stateErr != nil || localHash != state.LastSyncedHash
			if isLocalDirty {
				conflictPath := e.makeConflictPath(localPath)
				if err := os.Rename(localPath, conflictPath); err != nil {
					return err
				}
				rep.Conflicts++
			}
		}
	}

	if err := e.api.DownloadToFile(ctx, ev.FileID, localPath); err != nil {
		return err
	}
	info, err := os.Stat(localPath)
	if err != nil {
		return err
	}
	rep.Pulled++
	return e.store.UpsertSyncState(ctx, db.SyncState{
		RelPath:        relPath,
		FileID:         ev.FileID,
		LocalHash:      ev.SHA256Hash,
		LocalSize:      info.Size(),
		LocalMtimeNS:   info.ModTime().UnixNano(),
		RemoteVersion:  ev.Version,
		LastSyncedHash: ev.SHA256Hash,
	})
}

func (e *Engine) applyRemoteRename(ctx context.Context, ev contract.ManifestEvent, newRelPath string, rep *Report) error {
	oldState, err := e.store.GetSyncStateByFileID(ctx, ev.FileID)
	if err != nil {
		return e.applyRemoteUpsert(ctx, ev, newRelPath, rep)
	}
	oldPath := filepath.Join(e.cfg.SyncDir, filepath.FromSlash(oldState.RelPath))
	newPath := filepath.Join(e.cfg.SyncDir, filepath.FromSlash(newRelPath))
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(oldPath); err == nil {
		if err := os.Rename(oldPath, newPath); err != nil {
			return err
		}
	} else {
		if err := e.api.DownloadToFile(ctx, ev.FileID, newPath); err != nil {
			return err
		}
	}
	_ = e.store.DeleteSyncState(ctx, oldState.RelPath)
	oldState.RelPath = newRelPath
	oldState.RemoteVersion = ev.Version
	rep.Renamed++
	return e.store.UpsertSyncState(ctx, oldState)
}

func (e *Engine) applyRemoteDelete(ctx context.Context, ev contract.ManifestEvent, relPath string) error {
	if watcher.IsInternalFile(relPath) || e.ignore.ShouldIgnore(relPath) {
		return nil
	}
	localPath := filepath.Join(e.cfg.SyncDir, filepath.FromSlash(relPath))
	_ = os.Remove(localPath)
	return e.store.DeleteSyncState(ctx, relPath)
}

type localFileInfo struct {
	relPath string
	absPath string
	size    int64
	mtimeNS int64
	hash    string
}

func (e *Engine) push(ctx context.Context, rep *Report) error {
	prevList, err := e.store.ListSyncStates(ctx)
	if err != nil {
		return err
	}
	prevMap := make(map[string]db.SyncState, len(prevList))
	for _, st := range prevList {
		prevMap[st.RelPath] = st
	}

	diskMap := make(map[string]localFileInfo)
	untrackedCount := 0
	err = filepath.Walk(e.cfg.SyncDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if p != e.cfg.SyncDir {
				rel, relErr := filepath.Rel(e.cfg.SyncDir, p)
				if relErr == nil && e.ignore.ShouldIgnore(rel) {
					return filepath.SkipDir
				}
			}
			return nil
		}
		relRaw, err := filepath.Rel(e.cfg.SyncDir, p)
		if err != nil {
			return nil
		}
		rel, err := pathsanitize.Sanitize(relRaw)
		if err != nil || e.ignore.ShouldIgnore(rel) {
			return nil
		}
		if _, ok := prevMap[rel]; !ok {
			untrackedCount++
			if e.cfg.MaxUploadCount > 0 && untrackedCount > e.cfg.MaxUploadCount {
				return fmt.Errorf("%w: %d new local files exceed limit %d", ErrMassUploadGuardTriggered, untrackedCount, e.cfg.MaxUploadCount)
			}
		}
		// Never re-upload generated conflict copies automatically? Actually let them sync so no data is lost.
		lf := localFileInfo{
			relPath: rel,
			absPath: p,
			size:    info.Size(),
			mtimeNS: info.ModTime().UnixNano(),
		}
		if st, ok := prevMap[rel]; ok && st.LocalSize == lf.size && st.LocalMtimeNS == lf.mtimeNS {
			lf.hash = st.LocalHash
		} else {
			_, h, err := uploader.HashFile(p)
			if err != nil {
				return err
			}
			lf.hash = h
		}
		diskMap[rel] = lf
		return nil
	})
	if err != nil {
		return err
	}

	// Identify missing (deleted/renamed-away) and newly created local files.
	var missing []db.SyncState
	for rel, st := range prevMap {
		if _, ok := diskMap[rel]; !ok {
			missing = append(missing, st)
		}
	}
	var added []localFileInfo
	for rel, lf := range diskMap {
		if _, ok := prevMap[rel]; !ok {
			added = append(added, lf)
		}
	}

	// Rename heuristic: match missing state with added file of identical size + hash.
	matchedMissing := map[string]bool{}
	matchedAdded := map[string]bool{}
	for _, oldSt := range missing {
		for _, nw := range added {
			if matchedAdded[nw.relPath] {
				continue
			}
			if oldSt.FileID != "" && oldSt.LocalSize == nw.size && oldSt.LastSyncedHash == nw.hash {
				newVer, _, err := e.api.Rename(ctx, oldSt.FileID, nw.relPath, oldSt.RemoteVersion)
				if err == nil {
					_ = e.store.DeleteSyncState(ctx, oldSt.RelPath)
					_ = e.store.UpsertSyncState(ctx, db.SyncState{
						RelPath:        nw.relPath,
						FileID:         oldSt.FileID,
						LocalHash:      nw.hash,
						LocalSize:      nw.size,
						LocalMtimeNS:   nw.mtimeNS,
						RemoteVersion:  newVer,
						LastSyncedHash: nw.hash,
					})
					matchedMissing[oldSt.RelPath] = true
					matchedAdded[nw.relPath] = true
					rep.Renamed++
					break
				}
			}
		}
	}

	// Mass-delete safety guard.
	var toDelete []db.SyncState
	for _, st := range missing {
		if !matchedMissing[st.RelPath] {
			toDelete = append(toDelete, st)
		}
	}
	if len(toDelete) > 0 && len(prevList) > 0 {
		pct := (len(toDelete) * 100) / len(prevList)
		if len(toDelete) >= e.cfg.MaxDeleteCount || (len(prevList) >= 5 && pct > e.cfg.MaxDeletePercent) {
			return fmt.Errorf("%w: %d of %d tracked files missing (%d%%)", ErrSafetyGuardTriggered, len(toDelete), len(prevList), pct)
		}
	}

	// Upload new & modified files.
	for rel, lf := range diskMap {
		if matchedAdded[rel] {
			continue
		}
		st, existed := prevMap[rel]
		if existed && st.LastSyncedHash == lf.hash {
			continue
		}
		baseVer := int64(0)
		if existed {
			baseVer = st.RemoteVersion
		}
		upRes, err := uploader.UploadFile(ctx, e.api, lf.absPath, rel, baseVer, e.cfg.ChunkSize, "")
		if err != nil {
			return err
		}
		if err := e.store.UpsertSyncState(ctx, db.SyncState{
			RelPath:        rel,
			FileID:         upRes.FileID,
			LocalHash:      lf.hash,
			LocalSize:      lf.size,
			LocalMtimeNS:   lf.mtimeNS,
			RemoteVersion:  upRes.Version,
			LastSyncedHash: lf.hash,
		}); err != nil {
			return err
		}
		rep.Uploaded++
	}

	// Propagate safe deletes.
	for _, st := range toDelete {
		if st.FileID != "" {
			if err := e.api.Delete(ctx, st.FileID, st.RemoteVersion); err != nil {
				return err
			}
		}
		if err := e.store.DeleteSyncState(ctx, st.RelPath); err != nil {
			return err
		}
		rep.Deleted++
	}

	return nil
}

func (e *Engine) makeConflictPath(localPath string) string {
	dir := filepath.Dir(localPath)
	base := filepath.Base(localPath)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	shortID := e.cfg.ClientID
	if len(shortID) > 6 {
		shortID = shortID[:6]
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	return filepath.Join(dir, fmt.Sprintf("%s.conflict-%s-%s%s", name, stamp, shortID, ext))
}
