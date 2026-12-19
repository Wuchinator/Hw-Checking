//go:build !windows

package agent

import (
	"context"
	"errors"
)

// The agent only collects data on Windows; these stubs let it build and be
// tested elsewhere.

var errNotWindows = errors.New("агент работает только в Windows")

func runPowerShell(context.Context, string, []string) error { return errNotWindows }
func openURL(string) error                                  { return errNotWindows }
func showFile(string) error                                 { return errNotWindows }
