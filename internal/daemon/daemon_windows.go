//go:build windows

package daemon

import (
	"errors"
	"fmt"
	"os"

	"github.com/zhhc99/gpuctl/internal/config"
	"github.com/zhhc99/gpuctl/internal/ipc"
	"github.com/zhhc99/gpuctl/internal/locale"
	"golang.org/x/sys/windows/svc"
)

type gpuSvc struct{}

func (g *gpuSvc) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending}

	backendErr := initBackend()
	if backendErr != nil {
		fmt.Fprintf(os.Stderr, "daemon: backend error: %v\n", backendErr)
	} else {
		defer backend.Shutdown()
	}

	h := &daemonHandler{path: config.ConfigPath, backendErr: backendErr}

	srv, err := ipc.NewServer(h)
	if err != nil {
		var msg string
		if errors.Is(err, ipc.ErrAlreadyRunning) {
			msg = locale.T("err.service_already_running")
		} else {
			msg = fmt.Sprintf(locale.T("err.service_start_failed"), err)
		}
		s <- svc.Status{State: svc.Stopped}
		fmt.Fprintln(os.Stderr, msg)
		return false, 1
	}
	if backendErr == nil {
		h.loadOnStart()
	}
	defer h.stop()
	go srv.Serve()
	defer srv.Close()

	quit := make(chan struct{})
	defer close(quit)
	go h.runFanLoop(quit)

	s <- svc.Status{
		State:   svc.Running,
		Accepts: svc.AcceptStop | svc.AcceptShutdown,
	}

	for c := range r {
		switch c.Cmd {
		case svc.Stop, svc.Shutdown:
			s <- svc.Status{State: svc.StopPending}
			return false, 0
		}
	}
	return false, 0
}

func runDaemon() error {
	return svc.Run("gpuctl", &gpuSvc{})
}
