//go:build !android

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
	"path/filepath"
	"syscall"
	"time"
)

var errMonitorOwned = errors.New("another ResetWatch monitor owns this state directory")
var errServiceOffline = errors.New("ResetWatch monitor is unavailable")

type runningService struct {
	cancel context.CancelFunc
	done   chan struct{}
	s      *service
}

func (r *runningService) stop() {
	r.cancel()
	<-r.done
}

func sameUser(conn *net.UnixConn) bool {
	raw, err := conn.SyscallConn()
	if err != nil {
		return false
	}
	var ok bool
	_ = raw.Control(func(fd uintptr) {
		cred, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		ok = err == nil && cred.Uid == uint32(os.Geteuid())
	})
	return ok
}

type userListener struct{ *net.UnixListener }

func (l userListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if sameUser(conn) {
			return conn, nil
		}
		_ = conn.Close()
	}
}

func launchService(parent context.Context, dirs directories, embedded bool) (*runningService, error) {
	for _, dir := range []string{dirs.Config, dirs.State, filepath.Dir(dirs.socket)} {
		if err := prepareDir(dir); err != nil {
			return nil, fmt.Errorf("cannot prepare private application directory: %w", err)
		}
	}
	lock, err := privateOpen(filepath.Join(dirs.State, "monitor.lock"), syscall.O_CREAT|syscall.O_RDWR)
	if err != nil {
		return nil, errors.New("cannot access monitor lock")
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errMonitorOwned
		}
		return nil, fmt.Errorf("cannot acquire monitor lock: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = lock.Close()
		}
	}()
	if info, err := os.Lstat(dirs.socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("monitor socket path is occupied")
		}
		if err := os.Remove(dirs.socket); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: dirs.socket, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("create monitor socket: %w", err)
	}
	defer func() {
		if !ok {
			_ = listener.Close()
		}
	}()
	if err := os.Chmod(dirs.socket, 0600); err != nil {
		return nil, err
	}
	store := &localStore{configPath: filepath.Join(dirs.Config, "config.json"), statePath: filepath.Join(dirs.State, "state.json")}
	s, err := newService(store)
	if err != nil {
		return nil, fmt.Errorf("cannot open monitoring state: %w", err)
	}
	ctx, cancel := context.WithCancel(parent)
	r := &runningService{cancel: cancel, done: make(chan struct{}), s: s}
	mux := serviceRoutes(s, embedded, cancel)
	server := &http.Server{
		Handler: mux, ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 22 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 8192,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	go func() {
		defer close(r.done)
		defer lock.Close()
		go func() {
			if err := server.Serve(userListener{listener}); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serviceLog("local monitoring endpoint stopped")
				cancel()
			}
		}()
		s.run(ctx)
		stopCtx, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = server.Shutdown(stopCtx)
		_ = server.Close()
		_ = listener.Close()
	}()
	ok = true
	return r, nil
}

type operationError struct{ Error string }

func serviceRoutes(s *service, embedded bool, handoff func()) http.Handler {
	routes := http.NewServeMux()
	response := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	result := func(w http.ResponseWriter, err error) {
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			response(w, operationError{Error: err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	routes.HandleFunc("GET /snapshot", func(w http.ResponseWriter, _ *http.Request) { response(w, s.snapshot(true)) })
	routes.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) { response(w, s.snapshot(false)) })
	routes.HandleFunc("GET /configuration", func(w http.ResponseWriter, _ *http.Request) { response(w, s.config()) })
	routes.HandleFunc("PUT /configuration", func(w http.ResponseWriter, r *http.Request) {
		cfg := defaults()
		body := http.MaxBytesReader(w, r.Body, maxConfigBytes)
		decoder := json.NewDecoder(body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&cfg); err != nil || decoder.Decode(new(any)) != io.EOF {
			result(w, errors.New("invalid configuration"))
			return
		}
		result(w, s.setConfig(cfg))
	})
	routes.HandleFunc("POST /refresh", func(w http.ResponseWriter, _ *http.Request) {
		s.requestRefresh()
		result(w, nil)
	})
	routes.HandleFunc("POST /pause", func(w http.ResponseWriter, _ *http.Request) { result(w, s.setPause(true)) })
	routes.HandleFunc("POST /resume", func(w http.ResponseWriter, _ *http.Request) { result(w, s.setPause(false)) })
	routes.HandleFunc("POST /reload", func(w http.ResponseWriter, _ *http.Request) { s.reload(); result(w, nil) })
	routes.HandleFunc("POST /test", func(w http.ResponseWriter, r *http.Request) {
		channel := r.URL.Query().Get("channel")
		switch channel {
		case "", "desktop", "mobile":
			result(w, s.test(r.Context(), channel))
		default:
			result(w, errors.New("notification channel must be desktop or mobile"))
		}
	})
	routes.HandleFunc("POST /handoff", func(w http.ResponseWriter, _ *http.Request) {
		if !embedded {
			result(w, errMonitorOwned)
			return
		}
		result(w, nil)
		handoff()
	})
	return routes
}

type serviceClient struct{ http *http.Client }

func connectService(dirs directories) serviceClient {
	return serviceClient{http: &http.Client{
		Timeout: 22 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			if err := privateDir(filepath.Dir(dirs.socket)); err != nil {
				return nil, errServiceOffline
			}
			dial := net.Dialer{Timeout: time.Second}
			conn, err := dial.DialContext(ctx, "unix", dirs.socket)
			if err != nil {
				return nil, errServiceOffline
			}
			if !sameUser(conn.(*net.UnixConn)) {
				_ = conn.Close()
				return nil, errServiceOffline
			}
			return conn, nil
		}},
	}}
}

func (c serviceClient) call(method, path string, input, output any) error {
	var body []byte
	if input != nil {
		var err error
		body, err = json.Marshal(input)
		if err != nil {
			return errors.New("could not encode local request")
		}
	}
	r, err := http.NewRequest(method, "http://resetwatch"+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid local request")
	}
	resp, err := c.http.Do(r)
	if err != nil {
		return errServiceOffline
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var message operationError
		if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&message) == nil && message.Error != "" {
			return errors.New(message.Error)
		}
		return errors.New("monitor rejected the request")
	}
	if output != nil && json.NewDecoder(io.LimitReader(resp.Body, maxStateBytes+65536)).Decode(output) != nil {
		return errors.New("could not read monitor response")
	}
	return nil
}

func (c serviceClient) snapshot() (Snapshot, error) {
	var snapshot Snapshot
	err := c.call(http.MethodGet, "/snapshot", nil, &snapshot)
	return snapshot, err
}

func (c serviceClient) status() (Snapshot, error) {
	var snapshot Snapshot
	err := c.call(http.MethodGet, "/status", nil, &snapshot)
	return snapshot, err
}

func (c serviceClient) operations() desktopOperations {
	return desktopOperations{
		Snapshot: c.snapshot,
		Refresh:  func() error { return c.call(http.MethodPost, "/refresh", nil, nil) },
		Config: func() (Config, error) {
			var cfg Config
			err := c.call(http.MethodGet, "/configuration", nil, &cfg)
			return cfg, err
		},
		SaveConfig: func(cfg Config) error { return c.call(http.MethodPut, "/configuration", cfg, nil) },
		Pause: func(paused bool) error {
			endpoint := "/resume"
			if paused {
				endpoint = "/pause"
			}
			return c.call(http.MethodPost, endpoint, nil, nil)
		},
		Test: func() error { return c.call(http.MethodPost, "/test", nil, nil) },
	}
}
