//go:build linux

package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/zhhc99/gpuctl/internal/config"
	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
)

func runDaemon() error {
	if ipc.IsRunning() {
		return errors.New(locale.T("err.service_already_running"))
	}

	if os.Geteuid() != 0 {
		return errors.New(locale.T("err.need_root"))
	}

	signal.Ignore(syscall.SIGHUP)

	backendErr := initBackend()
	if backendErr != nil {
		fmt.Fprintf(os.Stderr, "daemon: backend error: %v\n", backendErr)
	} else {
		defer backend.Shutdown()
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	h := &daemonHandler{path: config.ConfigPath, backendErr: backendErr}

	srv, err := ipc.NewServer(h)
	if err != nil {
		if errors.Is(err, ipc.ErrAlreadyRunning) {
			return errors.New(locale.T("err.service_already_running"))
		}
		return fmt.Errorf(locale.T("err.service_start_failed"), err)
	}
	if backendErr == nil {
		h.loadOnStart()
	}
	defer h.stop()
	go srv.Serve()
	defer srv.Close()

	h.runFanLoop(ctx.Done())
	return nil
}
