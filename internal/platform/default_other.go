//go:build !darwin && !linux && !android && !windows

package platform

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
)

type otherPlatform struct {
	standardPlatform
}

var defaultPlatform Platform = otherPlatform{}

func (otherPlatform) BrowserCommand(_ context.Context, _ string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("unsupported platform for browser launch: %s", runtime.GOOS)
}

func (otherPlatform) IsHeadless() bool {
	return true
}
