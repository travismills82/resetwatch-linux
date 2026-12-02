//go:build !linux

package main

import "errors"

func protectedToken(string) (string, error) {
	return "", errors.New("ntfy token file support is available on Linux")
}
