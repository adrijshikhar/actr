//go:build darwin

package platform

import (
	"context"
	"os/exec"
)

type darwinPlatform struct {
	standardPlatform
}

var defaultPlatform Platform = darwinPlatform{}

func (p darwinPlatform) BrowserCommand(ctx context.Context, rawURL string) (*exec.Cmd, error) {
	return p.CommandContext(ctx, "open", rawURL), nil
}
