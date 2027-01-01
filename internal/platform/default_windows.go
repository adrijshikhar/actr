//go:build windows

package platform

import (
	"context"
	"os/exec"
)

type windowsPlatform struct {
	standardPlatform
}

var defaultPlatform Platform = windowsPlatform{}

func (p windowsPlatform) BrowserCommand(ctx context.Context, rawURL string) (*exec.Cmd, error) {
	return p.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", rawURL), nil
}
