//go:build linux || android

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
	"guiforcores/bridge/hotspot"
)

const base = "/data/adb/f50-hotspot-proxy"
const run = "/dev/f50-hotspot-proxy"
const config = base + "/pilot.json"

type gate struct{ *net.UnixListener }

func (g gate) Accept() (net.Conn, error) {
	for {
		c, e := g.AcceptUnix()
		if e != nil {
			return nil, e
		}
		raw, e := c.SyscallConn()
		ok := false
		if e == nil {
			_ = raw.Control(func(fd uintptr) {
				cred, e := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
				ok = e == nil && (cred.Uid == 0 || cred.Uid == 2000)
			})
		}
		if ok {
			return c, nil
		}
		_ = c.Close()
	}
}

type manager struct{ mu sync.Mutex }
type request struct {
	Args []hotspot.Edit `json:"args"`
}
type reply struct {
	Flag bool `json:"flag"`
	Data any  `json:"data"`
}

func answer(w http.ResponseWriter, ok bool, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(reply{ok, v})
}

func read(path string, limit int64) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e == nil && int64(len(b)) > limit {
		e = errors.New("file too large")
	}
	return b, e
}
func activePID() int {
	b, e := read(run+"/actual.pid", 20)
	if e != nil {
		return 0
	}
	p, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if p <= 0 {
		return 0
	}
	path, e := os.Readlink(fmt.Sprintf("/proc/%d/exe", p))
	if e != nil || path != base+"/sing-box" {
		return 0
	}
	args, e := read(fmt.Sprintf("/proc/%d/cmdline", p), 2048)
	if e != nil || !bytes.Contains(args, []byte("\x00run\x00")) ||
		!bytes.Contains(args, []byte("\x00-c\x00"+config+"\x00")) {
		return 0
	}
	if _, e = os.Stat(run + "/active.guard"); e != nil {
		return 0
	}
	return p
}

var runtimeHTTP = &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}

// Only the two known local controller endpoints are allowed. The live config
// determines which bind is currently in effect; never send its credential to
// an arbitrary address from the config.
func controllerAddress(data []byte) (string, error) {
	var value struct {
		Experimental struct {
			ClashAPI struct {
				Controller string `json:"external_controller"`
			} `json:"clash_api"`
		} `json:"experimental"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return "", errors.New("invalid controller configuration")
	}
	address := value.Experimental.ClashAPI.Controller
	switch address {
	case "127.0.0.1:17986", "192.168.0.1:17986":
		return address, nil
	default:
		return "", errors.New("unsupported local controller address")
	}
}

func clashGet(path string) (*http.Response, error) {
	if path != "/proxies/default-egress" && path != "/connections" {
		return nil, errors.New("invalid status endpoint")
	}
	b, e := read(base+"/clash.curlrc", 256)
	if e != nil {
		return nil, errors.New("status unavailable")
	}
	parts := strings.Split(strings.TrimSpace(string(b)), `Authorization: Bearer `)
	if len(parts) != 2 {
		return nil, errors.New("status unavailable")
	}
	secret := strings.TrimSuffix(parts[1], `"`)
	if len(secret) != 48 {
		return nil, errors.New("status unavailable")
	}
	if _, e = strconv.ParseUint(secret[:16], 16, 64); e != nil {
		return nil, errors.New("status unavailable")
	}
	configData, e := read(config, 1<<20)
	if e != nil {
		return nil, errors.New("status unavailable")
	}
	address, e := controllerAddress(configData)
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequest(http.MethodGet, "http://"+address+path, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	return runtimeHTTP.Do(req)
}

func current() string {
	res, e := clashGet("/proxies/default-egress")
	if e != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return ""
	}
	var sel struct {
		Now string `json:"now"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&sel) != nil {
		return ""
	}
	switch sel.Now {
	case "silk", "soul", "direct":
		return sel.Now
	}
	return ""
}

// Only aggregate counters leave this process; individual connection details
// and the controller credential never enter the WebUI response.
func traffic() *hotspot.TrafficInfo {
	res, e := clashGet("/connections")
	if e != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil
	}
	var data struct {
		Upload      uint64            `json:"uploadTotal"`
		Download    uint64            `json:"downloadTotal"`
		Connections []json.RawMessage `json:"connections"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&data) != nil {
		return nil
	}
	return &hotspot.TrafficInfo{Upload: data.Upload, Download: data.Download, Connections: len(data.Connections)}
}

func health() map[string]string {
	result := map[string]string{}
	for _, tag := range []string{"silk", "soul"} {
		path := run + "/" + tag + ".ok"
		info, err := os.Stat(path)
		value := "unknown"
		if err == nil && time.Since(info.ModTime()) < 30*time.Second {
			b, err := read(path, 16)
			if err == nil {
				switch strings.TrimSpace(string(b)) {
				case "yes":
					value = "up"
				case "no":
					value = "down"
				}
			}
		}
		result[tag] = value
	}
	return result
}

func view(data []byte) (hotspot.State, error) {
	s, e := hotspot.Read(data)
	if e != nil {
		return s, e
	}
	s.Running = activePID() != 0
	if s.Running {
		s.Current = current()
		s.Traffic = traffic()
		s.Health = health()
	}
	return s, nil
}

func writeTemp(data []byte) (string, error) {
	f, e := os.CreateTemp(base, ".policy-*.json")
	if e != nil {
		return "", e
	}
	name := f.Name()
	keep := false
	defer func() {
		_ = f.Close()
		if !keep {
			_ = os.Remove(name)
		}
	}()
	if _, e = f.Write(data); e != nil {
		return "", e
	}
	if e = f.Sync(); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	keep = true
	return name, nil
}
func syncDirectory() {
	d, e := os.Open(base)
	if e == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
func waitApply(old int, within time.Duration) bool {
	end := time.Now().Add(within)
	for time.Now().Before(end) {
		p := activePID()
		if p != 0 && p != old && current() != "" {
			return true
		}
		time.Sleep(400 * time.Millisecond)
	}
	return false
}
func apply(old, new []byte) error {
	pid := activePID()
	if pid == 0 {
		return errors.New("hotspot offline; no changes saved")
	}
	if _, e := os.Lstat(run + "/reload"); !errors.Is(e, os.ErrNotExist) {
		return errors.New("reload already pending; no changes saved")
	}
	temporary, err := writeTemp(new)
	if err != nil {
		return errors.New("cannot stage validated hotspot configuration")
	}
	defer os.Remove(temporary)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cli := exec.CommandContext(ctx, base+"/sing-box", "check", "-D", base, "-c", temporary)
	cli.Stdout, cli.Stderr = io.Discard, io.Discard
	if err = cli.Run(); err != nil {
		return errors.New("sing-box rejected the new configuration; running configuration unchanged")
	}
	latest, err := read(config, 1<<20)
	if err != nil || !bytes.Equal(latest, old) || activePID() != pid {
		return hotspot.ErrConflict
	}
	backup, err := writeTemp(old)
	if err != nil {
		return errors.New("cannot create hotspot rollback file")
	}
	defer os.Remove(backup)
	if err = os.Rename(backup, base+"/pilot.previous.json"); err != nil {
		return errors.New("cannot preserve hotspot rollback file")
	}
	syncDirectory()
	if err = os.Rename(temporary, config); err != nil {
		return errors.New("cannot install validated configuration")
	}
	syncDirectory()
	if err = os.WriteFile(run+"/reload", []byte("reload\n"), 0600); err == nil && waitApply(pid, 21*time.Second) {
		return nil
	}
	rollback, restoreErr := writeTemp(old)
	if restoreErr == nil {
		defer os.Remove(rollback)
		// Reverting changes requires the same atomic rename as the apply.
		restoreErr = os.Rename(rollback, config)
	}
	syncDirectory()
	if restoreErr != nil {
		return errors.New("hotspot apply failed; rollback needs administrator attention")
	}
	beforeRollback := activePID()
	if markErr := os.WriteFile(run+"/reload", []byte("reload\n"), 0600); markErr == nil && waitApply(beforeRollback, 18*time.Second) {
		return errors.New("hotspot apply failed; previous configuration restored")
	}
	return errors.New("hotspot apply failed; previous configuration is back on disk, runtime not confirmed")
}
func (m *manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || (r.URL.Path != "/state" && r.URL.Path != "/save") {
		http.NotFound(w, r)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	old, e := read(config, 1<<20)
	if e != nil {
		answer(w, false, "cannot read hotspot configuration")
		return
	}
	if r.URL.Path == "/save" {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, hotspot.MaxBody))
		d.DisallowUnknownFields()
		var req request
		if e = d.Decode(&req); e != nil || len(req.Args) != 1 || d.Decode(new(any)) != io.EOF {
			answer(w, false, "invalid change request")
			return
		}
		fresh, changed, e := hotspot.Change(old, req.Args[0])
		if e != nil {
			answer(w, false, e.Error())
			return
		}
		if changed {
			if e = apply(old, fresh); e != nil {
				answer(w, false, e.Error())
				return
			}
			old = fresh
		}
	}
	s, e := view(old)
	if e != nil {
		answer(w, false, e.Error())
		return
	}
	answer(w, true, s)
}
func main() {
	if os.Geteuid() != 0 {
		os.Exit(1)
	}
	dir := filepath.Dir(hotspot.SocketPath)
	if e := os.Mkdir(dir, 0710); e != nil && !errors.Is(e, os.ErrExist) {
		os.Exit(1)
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() {
		os.Exit(1)
	}
	if os.Chown(dir, 0, 2000) != nil || os.Chmod(dir, 0710) != nil {
		os.Exit(1)
	}
	if st, e := os.Lstat(hotspot.SocketPath); e == nil {
		if st.Mode()&os.ModeSocket == 0 {
			os.Exit(1)
		}
		if c, e := net.DialTimeout("unix", hotspot.SocketPath, time.Second); e == nil {
			c.Close()
			os.Exit(1)
		}
		if os.Remove(hotspot.SocketPath) != nil {
			os.Exit(1)
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		os.Exit(1)
	}
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: hotspot.SocketPath, Net: "unix"})
	if e != nil {
		os.Exit(1)
	}
	defer l.Close()
	if os.Chown(hotspot.SocketPath, 0, 2000) != nil || os.Chmod(hotspot.SocketPath, 0660) != nil {
		return
	}
	server := http.Server{Handler: &manager{}, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 58 * time.Second, MaxHeaderBytes: 4096}
	_ = server.Serve(gate{l})
}
