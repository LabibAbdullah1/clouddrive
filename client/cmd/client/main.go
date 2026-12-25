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
	"clouddrive/client/internal/db"
	"clouddrive/client/internal/syncer"
	"clouddrive/client/internal/watcher"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if len(os.Args) < 2 {
		fmt.Println("usage: clouddrive <login|sync|version>")
		os.Exit(2)
	}

	switch os.Args[1] {
	case "version":
		fmt.Println("0.2.0-m2")
	case "login":
		runLogin(os.Args[2:])
	case "sync":
		runSync(os.Args[2:])
	default:
		slog.Error("unknown command", "command", os.Args[1])
		os.Exit(2)
	}
}

func runLogin(args []string) {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	serverURL := fs.String("server", "", "server base URL")
	username := fs.String("username", "", "username")
	password := fs.String("password", "", "password")
	clientID := fs.String("client-id", "", "client device ID")
	deviceName := fs.String("device-name", "", "human device name")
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
	fmt.Println(res.AccessToken)
}

func runSync(args []string) {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	serverURL := fs.String("server", os.Getenv("CLOUDDRIVE_SERVER_URL"), "server base URL")
	token := fs.String("token", os.Getenv("CLOUDDRIVE_TOKEN"), "device bearer token")
	clientID := fs.String("client-id", os.Getenv("CLOUDDRIVE_CLIENT_ID"), "client device ID")
	syncDir := fs.String("dir", "", "local sync folder")
	dbPath := fs.String("db", "", "local SQLite state path")
	once := fs.Bool("once", false, "run a single sync cycle and exit")
	pollSec := fs.Int("poll", 30, "manifest poll interval in seconds")
	_ = fs.Parse(args)

	if *serverURL == "" || *token == "" || *clientID == "" || *syncDir == "" {
		slog.Error("-server, -token (or CLOUDDRIVE_TOKEN), -client-id, and -dir are required")
		os.Exit(2)
	}
	if *dbPath == "" {
		*dbPath = filepath.Join(*syncDir, ".clouddrive-state.db")
	}

	if err := os.MkdirAll(*syncDir, 0o755); err != nil {
		slog.Error("failed to create sync dir", "err", err)
		os.Exit(1)
	}

	store, err := db.Open(*dbPath)
	if err != nil {
		slog.Error("failed to open client db", "err", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()

	ignore := watcher.DefaultIgnoreMatcher()
	ignorePath := filepath.Join(*syncDir, ".syncignore")
	if loaded, err := watcher.LoadIgnoreFile(ignorePath); err == nil {
		ignore = loaded
	}

	eng := syncer.NewEngine(syncer.Config{
		ClientID: *clientID,
		SyncDir:  *syncDir,
	}, api.NewClient(*serverURL, *token, *clientID), store, ignore)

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

	w, err := watcher.New(*syncDir, 800*time.Millisecond, ignore)
	if err != nil {
		slog.Error("watcher init failed", "err", err)
		os.Exit(1)
	}
	defer func() { _ = w.Close() }()
	go w.Run(ctx)

	ticker := time.NewTicker(time.Duration(*pollSec) * time.Second)
	defer ticker.Stop()

	slog.Info("clouddrive-client watching", "dir", *syncDir, "server", *serverURL)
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
