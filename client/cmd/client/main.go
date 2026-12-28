package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"clouddrive/client/internal/api"
	"clouddrive/client/internal/config"
	"clouddrive/client/internal/credentials"
	"clouddrive/client/internal/db"
	"clouddrive/client/internal/syncer"
	"clouddrive/client/internal/watcher"
)

const version = "5.0.0"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if len(os.Args) < 2 {
		fmt.Println("usage: clouddrive <login|mount-login|sync|version>")
		os.Exit(2)
	}

	switch os.Args[1] {
	case "version":
		fmt.Println(version)
	case "login":
		runLogin(os.Args[2:])
	case "mount-login":
		runMountLogin(os.Args[2:])
	case "sync":
		runSync(os.Args[2:])
	default:
		slog.Error("unknown command", "command", os.Args[1])
		os.Exit(2)
	}
}

func runMountLogin(args []string) {
	fs := flag.NewFlagSet("mount-login", flag.ExitOnError)
	clientID := fs.String("client-id", os.Getenv("CLOUDDRIVE_CLIENT_ID"), "client device ID")
	password := fs.String("password", "", "WebDAV password to encrypt via DPAPI")
	outPath := fs.String("out", "", "override DPAPI output path")
	_ = fs.Parse(args)

	if *password == "" {
		slog.Error("-password is required")
		os.Exit(2)
	}
	dst := *outPath
	if dst == "" {
		dst = credentials.WebDAVPasswordPath(*clientID)
	}
	if err := credentials.Save(dst, *password); err != nil {
		slog.Error("failed to save encrypted WebDAV password", "err", err)
		os.Exit(1)
	}
	slog.Info("WebDAV password saved securely (DPAPI)", "path", dst)
}

func runLogin(args []string) {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	serverURL := fs.String("server", "", "server base URL")
	username := fs.String("username", "", "username")
	password := fs.String("password", "", "password")
	clientID := fs.String("client-id", "", "client device ID")
	deviceName := fs.String("device-name", "", "human device name")
	save := fs.Bool("save", true, "save encrypted token via DPAPI / user credential store")
	tokenPath := fs.String("token-file", "", "override path for encrypted token file")
	_ = fs.Parse(args)

	if *serverURL == "" || *username == "" || *password == "" || *clientID == "" {
		slog.Error("-server, -username, -password, and -client-id are required")
		os.Exit(2)
	}

	c := api.NewClient(*serverURL, "", *clientID)
	res, err := c.Login(context.Background(), *username, *password, *clientID, *deviceName)
	if err != nil {
		slog.Error("login failed", "err", err)
		os.Exit(1)
	}

	if *save {
		dst := *tokenPath
		if dst == "" {
			dst = credentials.DefaultPath(*clientID)
		}
		if err := credentials.Save(dst, res.AccessToken); err != nil {
			slog.Error("failed to save encrypted token", "err", err)
			os.Exit(1)
		}
		slog.Info("token saved securely", "path", dst, "client_id", *clientID)
		return
	}
	fmt.Println(res.AccessToken)
}

func runSync(args []string) {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	configPath := fs.String("config", "", "path to config.json")
	serverURL := fs.String("server", os.Getenv("CLOUDDRIVE_SERVER_URL"), "server base URL")
	token := fs.String("token", os.Getenv("CLOUDDRIVE_TOKEN"), "device bearer token (optional if saved via login)")
	tokenPath := fs.String("token-file", "", "override path for encrypted token file")
	clientID := fs.String("client-id", os.Getenv("CLOUDDRIVE_CLIENT_ID"), "client device ID")
	syncDir := fs.String("dir", "", "local sync folder")
	dbPath := fs.String("db", "", "local SQLite state path")
	once := fs.Bool("once", false, "run a single sync cycle and exit")
	pollSec := fs.Int("poll", 0, "manifest poll interval in seconds")
	_ = fs.Parse(args)

	var cfg config.Config
	if *configPath != "" {
		loaded, err := config.Load(*configPath)
		if err != nil {
			slog.Error("failed to load config", "path", *configPath, "err", err)
			os.Exit(1)
		}
		cfg = loaded
	} else {
		cfg.ApplyDefaults()
	}

	if *serverURL != "" {
		cfg.ServerURL = *serverURL
	}
	if *clientID != "" {
		cfg.ClientID = *clientID
	}
	if *syncDir != "" {
		cfg.SyncDir = *syncDir
	}
	if *pollSec > 0 {
		cfg.PollIntervalSeconds = *pollSec
	}

	if err := cfg.Validate(); err != nil {
		slog.Error("invalid configuration", "err", err)
		os.Exit(2)
	}

	tok := *token
	if tok == "" {
		src := *tokenPath
		if src == "" {
			src = credentials.DefaultPath(cfg.ClientID)
		}
		loadedTok, err := credentials.Load(src)
		if err != nil {
			slog.Error("no token provided and failed to load saved credential", "path", src, "err", err)
			os.Exit(2)
		}
		tok = loadedTok
	}

	if *dbPath == "" {
		*dbPath = config.DefaultStateDBPath(cfg.ClientID)
		_ = config.MigrateLegacyLocalFile(filepath.Join(cfg.SyncDir, ".clouddrive-state.db"), *dbPath, true)
	}

	if err := os.MkdirAll(cfg.SyncDir, 0o755); err != nil {
		slog.Error("failed to create sync dir", "err", err)
		os.Exit(1)
	}

	store, err := db.Open(*dbPath)
	if err != nil {
		slog.Error("failed to open client db", "err", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()

	ignorePath := config.DefaultIgnorePath()
	_ = config.MigrateLegacyLocalFile(filepath.Join(cfg.SyncDir, ".syncignore"), ignorePath, false)
	ignore, _ := watcher.LoadIgnoreFileMerged(ignorePath)

	eng := syncer.NewEngine(syncer.Config{
		ClientID:         cfg.ClientID,
		SyncDir:          cfg.SyncDir,
		ChunkSize:        cfg.ChunkSizeBytes,
		MaxDeletePercent: cfg.SafetyGuard.MaxDeletePercent,
		MaxDeleteCount:   cfg.SafetyGuard.MaxDeleteCount,
		MaxUploadCount:   cfg.SafetyGuard.MaxUploadCount,
	}, api.NewClient(cfg.ServerURL, tok, cfg.ClientID), store, ignore)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *once {
		rep, err := eng.SyncOnce(ctx)
		if err != nil {
			slog.Error("sync failed", "err", err)
			os.Exit(1)
		}
		slog.Info("sync complete", "pulled", rep.Pulled, "uploaded", rep.Uploaded, "renamed", rep.Renamed, "deleted", rep.Deleted, "conflicts", rep.Conflicts)
		return
	}

	debounce := time.Duration(cfg.DebounceMS) * time.Millisecond
	w, err := watcher.New(cfg.SyncDir, debounce, ignore)
	if err != nil {
		slog.Error("watcher init failed", "err", err)
		os.Exit(1)
	}
	defer func() { _ = w.Close() }()
	go w.Run(ctx)

	ticker := time.NewTicker(time.Duration(cfg.PollIntervalSeconds) * time.Second)
	defer ticker.Stop()

	slog.Info("clouddrive-client watching", "version", version, "dir", cfg.SyncDir, "server", cfg.ServerURL)
	for {
		rep, err := eng.SyncOnce(ctx)
		if err != nil {
			slog.Warn("sync cycle error", "err", err)
		} else if rep.Pulled+rep.Uploaded+rep.Renamed+rep.Deleted+rep.Conflicts > 0 {
			slog.Info("sync cycle", "pulled", rep.Pulled, "uploaded", rep.Uploaded, "renamed", rep.Renamed, "deleted", rep.Deleted, "conflicts", rep.Conflicts)
		}

		select {
		case <-ctx.Done():
			slog.Info("stopping clouddrive-client")
			return
		case <-w.Events():
		case <-ticker.C:
		}
	}
}
