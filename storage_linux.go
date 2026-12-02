package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type directories struct {
	Config, State, Data, Cache string
	socket                     string
}

func appDirectories() (directories, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return directories{}, errors.New("cannot locate the user home directory")
	}
	dir := func(variable string, path ...string) string {
		if base := os.Getenv(variable); filepath.IsAbs(base) {
			return filepath.Join(base, "resetwatch")
		}
		return filepath.Join(append(append([]string{home}, path...), "resetwatch")...)
	}
	d := directories{
		Config: dir("XDG_CONFIG_HOME", ".config"),
		State:  dir("XDG_STATE_HOME", ".local", "state"),
		Data:   dir("XDG_DATA_HOME", ".local", "share"),
		Cache:  dir("XDG_CACHE_HOME", ".cache"),
	}
	d.socket = filepath.Join(d.State, "monitor.sock")
	if path := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(path) && privateDir(path) == nil {
		d.socket = filepath.Join(path, "resetwatch-"+digest(d.State)[:16], "monitor.sock")
	}
	return d, nil
}

func privateDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errors.New("ResetWatch directories must be private and owned by this user")
	}
	return nil
}

func prepareDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	return privateDir(path)
}

func privateOpen(path string, flags int) (*os.File, error) {
	fd, err := syscall.Open(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
		info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		f.Close()
		return nil, errors.New("ResetWatch files must be private, regular and owned by this user")
	}
	return f, nil
}

func readData(path string, limit int64) ([]byte, error) {
	f, err := privateOpen(path, syscall.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("ResetWatch data file exceeds its size limit")
	}
	return b, err
}

func atomicWrite(path string, b []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".resetwatch-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(b); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}

const maxStateBytes = 64 << 20
const maxConfigBytes = 128 << 10

type localStore struct {
	configPath, statePath string
	lastState             []byte
}

func (s *localStore) readConfig() (Config, error) {
	cfg := defaults()
	b, err := readData(s.configPath, maxConfigBytes)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return cfg, errors.New("invalid configuration JSON")
	}
	return cfg, validateConfig(cfg)
}

func (s *localStore) writeConfig(cfg Config) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.configPath, append(b, '\n'))
}

var errFutureSchema = errors.New("history was written by a newer ResetWatch version")

func decodeState(b []byte) (State, error) {
	var state State
	if err := json.Unmarshal(b, &state); err != nil || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return state, errors.New("invalid history JSON")
	}
	if state.Schema > newState().Schema {
		return state, errFutureSchema
	}
	state.normalize()
	return state, nil
}

func (s *localStore) readState() (State, string, error) {
	b, readErr := readData(s.statePath, maxStateBytes)
	if readErr == nil {
		state, err := decodeState(b)
		if err == nil {
			s.lastState = b
			return state, "", nil
		}
		if errors.Is(err, errFutureSchema) {
			return State{}, "", err
		}
		if err := os.Rename(s.statePath, s.statePath+".corrupt-"+time.Now().UTC().Format("20060102T150405.000000000")); err != nil {
			return State{}, "", err
		}
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return State{}, "", readErr
	}
	backup, err := readData(s.statePath+".previous", maxStateBytes)
	if err == nil {
		recovered, decodeErr := decodeState(backup)
		if decodeErr == nil {
			if err := atomicWrite(s.statePath, backup); err != nil {
				return State{}, "", err
			}
			s.lastState = backup
			// A published alert may be newer than the backup. Import the next
			// feed snapshot quietly and discard uncertain queued deliveries.
			clear(recovered.Initialized)
			clear(recovered.Pending)
			return recovered, "Recovered history from the last valid backup", nil
		}
		if errors.Is(decodeErr, errFutureSchema) {
			return State{}, "", decodeErr
		}
	}
	if readErr == nil {
		return newState(), "Corrupt history retained for recovery; a new history was started", nil
	}
	return newState(), "", nil
}

func (s *localStore) writeState(state State) error {
	b, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if len(b) > maxStateBytes {
		return errors.New("history has reached its storage limit")
	}
	if bytes.Equal(b, s.lastState) {
		return nil
	}
	if len(s.lastState) != 0 {
		if err := atomicWrite(s.statePath+".previous", s.lastState); err != nil {
			return err
		}
	}
	if err := atomicWrite(s.statePath, b); err != nil {
		return err
	}
	s.lastState = b
	return nil
}

func (s *localStore) load() (Config, State, string, error) {
	cfg, err := s.readConfig()
	issue := ""
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := s.writeConfig(cfg); err != nil {
			return Config{}, State{}, "", err
		}
	case err != nil:
		// Leave the original file available for repair. Defaults cannot send mobile notifications.
		cfg = defaults()
		issue = readIssue("Configuration")
	}
	state, recovery, err := s.readState()
	if recovery != "" {
		if issue != "" {
			issue += ". "
		}
		issue += recovery
	}
	return cfg, state, issue, err
}
