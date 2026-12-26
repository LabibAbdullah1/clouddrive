package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"clouddrive/server/internal/api"
	"clouddrive/server/internal/db"
	"clouddrive/server/internal/storage"
	"clouddrive/server/internal/webdav"
	"clouddrive/server/internal/webui"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	switch cmd {
	case "serve":
		runServe(os.Args[2:])
	case "init-user":
		runInitUser(os.Args[2:])
	case "reset-password":
		runResetPassword(os.Args[2:])
	case "reindex":
		runReindex(os.Args[2:])
	default:
		slog.Error("unknown command", "command", cmd)
		os.Exit(2)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("CLOUDDRIVE_ADDR", ":8080"), "HTTP listen address")
	dataDir := fs.String("data-dir", envOr("CLOUDDRIVE_DATA_DIR", "./clouddrive_data"), "storage root directory")
	dbPath := fs.String("db", envOr("CLOUDDRIVE_DB_PATH", ""), "SQLite database path (default <data-dir>/clouddrive.db)")
	enableWebDAV := fs.Bool("webdav", envOr("CLOUDDRIVE_ENABLE_WEBDAV", "true") == "true", "enable /webdav/ endpoint with metadata sync hooks")
	_ = fs.Parse(args)

	if *dbPath == "" {
		*dbPath = filepath.Join(*dataDir, "clouddrive.db")
	}

	store, err := db.Open(*dbPath)
	if err != nil {
		slog.Error("failed to open database", "err", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()

	blobs := storage.NewLocalStore(*dataDir)
	if err := blobs.EnsureDirs(); err != nil {
		slog.Error("failed to initialize storage dirs", "err", err)
		os.Exit(1)
	}

	cfg := api.DefaultConfig()
	apiSrv := api.NewServer(store, blobs, cfg)

	rootMux := http.NewServeMux()
	apiHandler := apiSrv.Handler()
	uiHandler := webui.Handler()
	rootMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/" || p == "/index.html" || strings.HasPrefix(p, "/assets/") ||
			p == "/manifest.webmanifest" || p == "/sw.js" || p == "/icon.svg" {
			uiHandler.ServeHTTP(w, r)
			return
		}
		if p == "/healthz" || p == "/readyz" || strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/s/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && strings.Contains(r.Header.Get("Accept"), "text/html") {
			webui.RenderErrorPage(
				w,
				http.StatusNotFound,
				"Halaman tidak ditemukan",
				"Alamat yang Anda tuju tidak tersedia atau Anda tidak memiliki akses ke path ini.",
				"/",
				"Kembali ke CloudDrive",
			)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"halaman atau endpoint tidak ditemukan","retryable":false}}`))
	})
	if *enableWebDAV {
		rootMux.Handle("/webdav/", webdav.NewHandler(store, *dataDir, cfg.TrashRetentionDays))
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           rootMux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Background orphan-chunk & expired-trash sweeper.
	go func() {
		chunkTicker := time.NewTicker(time.Hour)
		trashTicker := time.NewTicker(6 * time.Hour)
		defer chunkTicker.Stop()
		defer trashTicker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-chunkTicker.C:
				if removed, err := blobs.SweepExpiredChunks(cfg.ChunkTTL); err != nil {
					slog.Warn("chunk sweep failed", "err", err)
				} else if removed > 0 {
					slog.Info("swept expired chunk sessions", "removed", removed)
				}
				if ids, err := store.ExpireUploadSessions(ctx, time.Now().UTC()); err == nil && len(ids) > 0 {
					slog.Info("expired upload sessions in db", "count", len(ids))
				}
			case <-trashTicker.C:
				now := time.Now().UTC()
				deleted, err := store.ListDeletedFiles(ctx)
				if err != nil {
					continue
				}
				purged := 0
				for _, f := range deleted {
					if f.PurgeAfter != nil && now.After(*f.PurgeAfter) {
						if rec, pErr := store.PurgeFileTx(ctx, f.FileID); pErr == nil {
							_ = blobs.DeleteTrash(rec.FileID, rec.RelPath)
							_ = blobs.DeleteBlob(rec.RelPath)
							purged++
						}
					}
				}
				if purged > 0 {
					slog.Info("auto-purged expired trash files", "count", purged)
				}
			}
		}
	}()

	go func() {
		slog.Info("clouddrive-server listening", "addr", *addr, "data_dir", *dataDir, "db", *dbPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server exited unexpectedly", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "err", err)
	}
}

func runInitUser(args []string) {
	fs := flag.NewFlagSet("init-user", flag.ExitOnError)
	dataDir := fs.String("data-dir", envOr("CLOUDDRIVE_DATA_DIR", "./clouddrive_data"), "storage root directory")
	dbPath := fs.String("db", envOr("CLOUDDRIVE_DB_PATH", ""), "SQLite database path")
	username := fs.String("username", "", "username")
	password := fs.String("password", "", "password")
	_ = fs.Parse(args)

	if *username == "" || *password == "" {
		slog.Error("username and password are required")
		os.Exit(2)
	}
	if *dbPath == "" {
		*dbPath = filepath.Join(*dataDir, "clouddrive.db")
	}

	store, err := db.Open(*dbPath)
	if err != nil {
		slog.Error("failed to open database", "err", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()

	hash, err := bcrypt.GenerateFromPassword([]byte(*password), 12)
	if err != nil {
		slog.Error("failed to hash password", "err", err)
		os.Exit(1)
	}

	u, err := store.CreateUser(context.Background(), *username, string(hash))
	if err != nil {
		slog.Error("failed to create user", "err", err)
		os.Exit(1)
	}
	slog.Info("user created", "user_id", u.UserID, "username", u.Username, "role", u.Role)
}

func runResetPassword(args []string) {
	fs := flag.NewFlagSet("reset-password", flag.ExitOnError)
	dataDir := fs.String("data-dir", envOr("CLOUDDRIVE_DATA_DIR", "./clouddrive_data"), "storage root directory")
	dbPath := fs.String("db", envOr("CLOUDDRIVE_DB_PATH", ""), "SQLite database path")
	username := fs.String("username", "", "username")
	password := fs.String("password", "", "new password")
	keepDevices := fs.Bool("keep-devices", false, "keep existing device tokens active")
	_ = fs.Parse(args)

	if *username == "" || *password == "" {
		slog.Error("username and password are required")
		os.Exit(2)
	}
	if len(*password) < 8 {
		slog.Error("password must be at least 8 characters")
		os.Exit(2)
	}
	if *dbPath == "" {
		*dbPath = filepath.Join(*dataDir, "clouddrive.db")
	}

	store, err := db.Open(*dbPath)
	if err != nil {
		slog.Error("failed to open database", "err", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()

	u, err := store.GetUserByUsername(context.Background(), *username)
	if err != nil {
		slog.Error("user not found", "username", *username)
		os.Exit(1)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(*password), 12)
	if err != nil {
		slog.Error("failed to hash password", "err", err)
		os.Exit(1)
	}
	if err := store.UpdateUserPassword(context.Background(), u.UserID, string(hash)); err != nil {
		slog.Error("failed to update password", "err", err)
		os.Exit(1)
	}
	if !*keepDevices {
		_ = store.RevokeAllUserDevices(context.Background(), u.UserID)
	}
	slog.Info("password updated", "user_id", u.UserID, "username", u.Username, "devices_revoked", !*keepDevices)
}

func runReindex(args []string) {
	fs := flag.NewFlagSet("reindex", flag.ExitOnError)
	dataDir := fs.String("data-dir", envOr("CLOUDDRIVE_DATA_DIR", "./clouddrive_data"), "storage root directory")
	dbPath := fs.String("db", envOr("CLOUDDRIVE_DB_PATH", ""), "SQLite database path")
	_ = fs.Parse(args)

	if *dbPath == "" {
		*dbPath = filepath.Join(*dataDir, "clouddrive.db")
	}

	store, err := db.Open(*dbPath)
	if err != nil {
		slog.Error("failed to open database", "err", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()

	blobs := storage.NewLocalStore(*dataDir)
	if err := blobs.EnsureDirs(); err != nil {
		slog.Error("failed to ensure dirs", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()
	indexed := 0
	err = blobs.WalkBlobs(func(relPath string, info os.FileInfo) error {
		if _, err := store.GetActiveFileByPath(ctx, relPath); err == nil {
			return nil
		}
		f, _, err := blobs.OpenBlob(relPath)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(h, f)
		_ = f.Close()
		if err != nil {
			return err
		}
		if _, err := store.UpsertFileTx(ctx, relPath, n, hex.EncodeToString(h.Sum(nil)), 0, "system_reindex"); err != nil {
			slog.Warn("reindex skipped file", "path", relPath, "err", err)
			return nil
		}
		indexed++
		return nil
	})
	if err != nil {
		slog.Error("reindex failed", "err", err)
		os.Exit(1)
	}
	slog.Info("reindex complete", "indexed", indexed)
}
