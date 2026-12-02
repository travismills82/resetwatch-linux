package main

import (
	"errors"
	"syscall"
)

func protectedToken(path string) (string, error) {
	f, err := privateOpen(path, syscall.O_RDONLY)
	if err != nil {
		return "", errors.New("ntfy token file must be private, regular and owned by this user")
	}
	return readToken(f)
}
