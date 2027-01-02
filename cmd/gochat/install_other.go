//go:build !linux

package main

import "errors"

func installationCommand(cmd string, args []string) error {
	return errors.New("system service installation is Linux-only; use gochat run for portable foreground use")
}
