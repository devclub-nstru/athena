package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/config"
	"github.com/devclub-nstru/athena/internal/database"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	email := flag.String("email", "", "email address for the initial admin user (required)")
	name := flag.String("name", "Admin", "display name for the admin user")
	keyName := flag.String("key-name", "bootstrap-admin", "label stored for the backup key")
	outPath := flag.String("out", "", "optional path to write the signed PEM key (0600); prints to stdout if omitted")
	expiresIn := flag.String("expires-in", "", "optional Go duration for key expiration (e.g. 720h)")
	force := flag.Bool("force", false, "allow creating/promoting an admin even if an active admin already exists")
	flag.Parse()

	if strings.TrimSpace(*email) == "" {
		return errors.New("--email is required")
	}

	var expiresAt *time.Time
	if raw := strings.TrimSpace(*expiresIn); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return fmt.Errorf("invalid --expires-in %q: must be a positive duration like 720h", raw)
		}
		t := time.Now().UTC().Add(d)
		expiresAt = &t
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if !cfg.Auth.HasPrivateKey() {
		return errors.New("AUTH_PRIVATE_KEY_PATH is not set in environment or .env")
	}

	signer, err := auth.LoadKeySigner(cfg.Auth.PrivateKeyPath, cfg.Auth.PreviousPublicKeyPaths...)
	if err != nil {
		return fmt.Errorf("load private key: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	db, err := database.New(ctx, cfg.Database, logger)
	if err != nil {
		return fmt.Errorf("init database: %w", err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		return fmt.Errorf("connect database: %w", err)
	}

	auditSvc := audit.NewService(audit.NewPostgresRepository(db.Pool), logger)
	repo := auth.NewPostgresRepository(db.Pool)
	svc := auth.NewService(cfg, repo, signer, logger)
	svc.SetAuditor(auditSvc)

	user, keyResp, err := svc.BootstrapAdmin(ctx, *email, *name, *keyName, expiresAt, *force)
	if err != nil {
		var appErr *apperror.Error
		if errors.As(err, &appErr) && appErr.Code == "email_already_exists" {
			if !confirmPromote(strings.TrimSpace(strings.ToLower(*email))) {
				return errors.New("aborted")
			}
			user, keyResp, err = svc.PromoteExistingToAdmin(ctx, *email, *keyName, expiresAt, *force)
			if err != nil {
				return err
			}
		} else {
			return err
		}
	}

	fmt.Fprintf(os.Stderr, "Bootstrapped admin user %s (%s) with backup key id=%s fingerprint=%s\n",
		user.Email, user.ID, keyResp.Key.KeyID, keyResp.Key.Fingerprint)

	if path := strings.TrimSpace(*outPath); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
		if err := os.WriteFile(path, []byte(keyResp.PEM), 0o600); err != nil {
			return fmt.Errorf("write backup key to %q: %w", path, err)
		}
		fmt.Fprintf(os.Stderr, "Saved backup key PEM to %s (mode 0600)\n", path)
		return nil
	}

	fmt.Print(keyResp.PEM)
	return nil
}

func confirmPromote(email string) bool {
	fmt.Fprintf(os.Stderr, "User %q already exists. Promote to admin and issue a backup key? [y/N]: ", email)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}
