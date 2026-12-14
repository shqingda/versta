package main

import (
	"context"
	"log"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/shqingda/versta/daemon"
)

const daemonVersion = "1"

func daemonSocketPath(demo string) string {
	dir := verstaDir()
	if demo != "" {
		dir = filepath.Join(demo, ".versta-data")
	}
	return filepath.Join(dir, "daemon.sock")
}

func runDaemon(demo string) error {
	dir := verstaDir()
	if demo != "" {
		dir = filepath.Join(demo, ".versta-data")
	}
	rotLog, err := daemon.OpenRotatingLog(filepath.Join(dir, "runtime.log"), 5<<20, 3)
	if err == nil {
		defer rotLog.Close()
		log.SetOutput(rotLog)
	}
	kernel, closeKernel, err := startOgma(demo)
	if err != nil {
		return err
	}
	defer closeKernel()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := daemon.NewServer(daemonSocketPath(demo), daemonVersion, kernel, stop)
	if err := srv.Start(ctx); err != nil {
		return err
	}
	defer srv.Close()
	<-ctx.Done()
	return nil
}

func quitDaemon(demo string) error {
	return daemon.RequestShutdown(context.Background(), daemonSocketPath(demo), daemonVersion)
}
