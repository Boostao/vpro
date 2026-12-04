package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/boostao/vpro/app/internal/cloudgateway"
	"github.com/boostao/vpro/app/internal/cloudsync"
	"github.com/boostao/vpro/app/internal/lifecycle"
)

// SyncRuntime owns the live HTTP gateway and underlying PostgreSQL pools for graceful shutdown.
type SyncRuntime struct {
	Server    *cloudgateway.Server
	executor  *cloudsync.ServerExecutor
	authStore *cloudgateway.PGLiveUserStore
}

// Close releases all PostgreSQL pools cleanly.
func (r *SyncRuntime) Close() {
	if r == nil {
		return
	}
	if r.executor != nil {
		r.executor.Close()
	}
	if r.authStore != nil {
		r.authStore.Close()
	}
}

// sweepStaleTempFiles cleans up orphaned vpro-* temp files left behind by a prior crash
// inside the disk-backed VPRO_SYNC_TMP_DIR volume.
func sweepStaleTempFiles(dir string) int {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return 0
	}
	entries, err := os.ReadDir(trimmed)
	if err != nil {
		return 0
	}
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "vpro-") {
			continue
		}
		if err := os.Remove(filepath.Join(trimmed, name)); err == nil {
			removed++
		}
	}
	return removed
}

// BuildSyncServer initializes either an idle healthy server (when VPRO_CLOUD_PG_CONTRIB_DSN is unset)
// or a fully wired Cloud BECMaster Sync HTTP Gateway backed by bounded PG pools and live auth.users checks.
func BuildSyncServer(ctx context.Context, cfg SyncConfig) (*SyncRuntime, error) {
	if removed := sweepStaleTempFiles(cfg.TempDir); removed > 0 {
		log.Printf("vpro-sync: swept %d stale temporary file(s) from %s", removed, cfg.TempDir)
	}
	secrets := cfg.RedactSecrets()
	if !cfg.Configured() {
		srv, err := cloudgateway.NewServer(cloudgateway.Config{
			TempDir:       cfg.TempDir,
			RedactSecrets: secrets,
		})
		if err != nil {
			return nil, fmt.Errorf("create idle cloudgateway server: %w", err)
		}
		return &SyncRuntime{Server: srv}, nil
	}

	pubKeys, err := cloudgateway.NewPublicKeySource(cloudgateway.PublicKeySourceConfig{
		StaticPublicKeyRaw: cfg.AuthPublicKey,
		PublicKeyURL:       cfg.AuthPublicKeyURL,
	})
	if err != nil {
		return nil, fmt.Errorf("configure Ed25519 public key verifier: %w", err)
	}

	authStore, err := cloudgateway.NewPGLiveUserStore(ctx, cfg.AuthROPGDSN, cfg.AllowInsecureAuthTLS)
	if err != nil {
		return nil, fmt.Errorf("open read-only auth user store: %w", err)
	}

	exec, err := cloudsync.NewServerExecutor(ctx, cloudsync.ServerConfig{
		ContribDSN:          cfg.CloudContribDSN,
		CustodianDSN:        cfg.CloudCustodianDSN,
		ContribMaxConns:     cfg.ContribMaxConns,
		CustodianMaxConns:   cfg.CustodianMaxConns,
		AllowInsecureDevTLS: cfg.AllowInsecureCloudTLS,
	})
	if err != nil {
		authStore.Close()
		return nil, fmt.Errorf("open BECMaster PostgreSQL executor: %w", err)
	}

	authenticator, err := cloudgateway.NewAuthenticator(pubKeys, authStore, nil, secrets...)
	if err != nil {
		exec.Close()
		authStore.Close()
		return nil, fmt.Errorf("create gateway authenticator: %w", err)
	}

	srv, err := cloudgateway.NewServer(cloudgateway.Config{
		Backend:       exec,
		Auth:          authenticator,
		TempDir:       cfg.TempDir,
		RedactSecrets: secrets,
	})
	if err != nil {
		exec.Close()
		authStore.Close()
		return nil, fmt.Errorf("create cloudgateway server: %w", err)
	}

	return &SyncRuntime{
		Server:    srv,
		executor:  exec,
		authStore: authStore,
	}, nil
}

func main() {
	showVersion := flag.Bool("version", false, "print build version metadata and exit")
	flag.Parse()

	if *showVersion {
		info := lifecycle.CurrentBuildInfo()
		fmt.Printf("vpro-sync %s (%s, commit %s, built %s)\n", info.AppVersion, info.BuildMode, info.GitCommit, info.BuildDate)
		return
	}

	cfg, err := LoadSyncConfig(os.LookupEnv)
	if err != nil {
		log.Fatalf("vpro-sync configuration error: %v", err)
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	rt, err := BuildSyncServer(rootCtx, cfg)
	if err != nil {
		log.Fatalf("vpro-sync startup failed: %v", err)
	}
	defer rt.Close()

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           rt.Server,
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		mode := "active"
		if !cfg.Configured() {
			mode = "idle (VPRO_CLOUD_PG_CONTRIB_DSN unset)"
		}
		log.Printf("vpro-sync listening on %s (env=%s, mode=%s, custodianPool=%v, pubKeyURL=%q)",
			cfg.ListenAddr, cfg.Env, mode, cfg.CloudCustodianDSN != "", cfg.AuthPublicKeyURL)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("sync server: %w", err)
		}
	}()

	select {
	case <-rootCtx.Done():
		log.Printf("vpro-sync shutting down gracefully...")
	case serveErr := <-errCh:
		log.Printf("vpro-sync fatal listener error: %v", serveErr)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}
