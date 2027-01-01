//go:build linux && !android

package platform

import (
	"context"
	"os"
	"os/exec"
)

type linuxPlatform struct {
	standardPlatform
}

var defaultPlatform Platform = linuxPlatform{}

func (p linuxPlatform) BrowserCommand(ctx context.Context, rawURL string) (*exec.Cmd, error) {
	if p.IsHeadless() {
		return nil, ErrHeadlessEnvironment
	}
	return p.CommandContext(ctx, "xdg-open", rawURL), nil
}

func (linuxPlatform) IsHeadless() bool {
	return os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == ""
}
