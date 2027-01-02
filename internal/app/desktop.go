package app

import (
	"errors"
	"net"
	"net/http"
	"os"
	"syscall"
	"time"
)

// Only the FPK launcher supplies this path. Keep the TCP admin listener
// available for recovery if the NAS cannot create the gateway socket.
func (a *App) serveDesktop(path string) {
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		// Do not unlink a live endpoint or a non-socket file.
		conn, dialErr := net.DialTimeout("unix", path, time.Second)
		if dialErr == nil {
			conn.Close()
		} else if errors.Is(dialErr, syscall.ECONNREFUSED) {
			_ = os.Remove(path)
		}
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		a.logger.Error("fnOS desktop socket unavailable; use management port", "error", err)
		return
	}
	if err := os.Chmod(path, 0660); err != nil {
		ln.Close()
		a.logger.Error("fnOS desktop socket permissions", "error", err)
		return
	}
	// http.Server tracks both listeners and drains them together on Shutdown.
	go func() {
		if err := a.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.logger.Error("fnOS desktop listener stopped", "error", err)
		}
	}()
}
