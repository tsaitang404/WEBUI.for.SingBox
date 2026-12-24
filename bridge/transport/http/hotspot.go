package httptransport

import (
	"bytes"
	"context"
	"io"
	"net"
	stdhttp "net/http"
	"time"

	"guiforcores/bridge/hotspot"
)

var hotspotClient = &stdhttp.Client{
	Timeout: 57 * time.Second,
	Transport: &stdhttp.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 2 * time.Second}
			return d.DialContext(ctx, "unix", hotspot.SocketPath)
		},
		DisableKeepAlives: true,
	},
	CheckRedirect: func(_ *stdhttp.Request, _ []*stdhttp.Request) error { return stdhttp.ErrUseLastResponse },
}

func (s *Server) hotspotRoute(w stdhttp.ResponseWriter, r *stdhttp.Request) {
	if r.Method != stdhttp.MethodPost {
		stdhttp.Error(w, "Method not allowed", stdhttp.StatusMethodNotAllowed)
		return
	}
	// Mode is independent of login-password setup. A missing password must not
	// fall back to the standalone UI or permit a second core launcher.
	if r.URL.Path == "/api/hotspot/mode" {
		jsonResponse(w, FlagResult{Flag: hotspot.Configured()})
		return
	}
	if s.options.Auth.SecretHash() == "" {
		jsonResponse(w, FlagResult{Flag: false, Data: "set a WebUI password before managing hotspot routing"})
		return
	}
	to := "/state"
	if r.URL.Path == "/api/hotspot/save" {
		to = "/save"
	}
	body, err := io.ReadAll(stdhttp.MaxBytesReader(w, r.Body, hotspot.MaxBody))
	if err != nil {
		jsonResponse(w, FlagResult{Flag: false, Data: "invalid hotspot request"})
		return
	}
	req, err := stdhttp.NewRequestWithContext(r.Context(), stdhttp.MethodPost, "http://hotspot"+to, bytes.NewReader(body))
	if err != nil {
		jsonResponse(w, FlagResult{Flag: false, Data: "invalid hotspot request"})
		return
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := hotspotClient.Do(req)
	if err != nil {
		jsonResponse(w, FlagResult{Flag: false, Data: "hotspot manager not available on this device"})
		return
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, hotspot.MaxBody+1))
	if err != nil || len(out) > hotspot.MaxBody || res.StatusCode != 200 {
		jsonResponse(w, FlagResult{Flag: false, Data: "invalid response from hotspot manager"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(out)
}

// Android's authenticated browser may still have an old standalone tab open.
func hotspotOwnsLauncher(path string) bool {
	if !hotspot.Configured() {
		return false
	}
	switch path {
	case "/api/rpc/kernel.v1.KernelRuntimeService/StartCore",
		"/api/rpc/kernel.v1.KernelRuntimeService/StartCoreWithProfile",
		"/api/rpc/kernel.v1.KernelRuntimeService/RestartCore",
		"/api/rpc/kernel.v1.KernelRuntimeService/StopCore":
		return true
	default:
		return false
	}
}
