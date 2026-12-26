//go:build linux && !android && (headless || (!amd64 && !arm64))

package main

import (
	"context"
	"errors"
)

const desktopBuilt = false

func runDesktop(_ context.Context, _ desktopOperations, _ bool) error {
	return errors.New("this build provides headless operation; use resetwatch --daemon")
}
