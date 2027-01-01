package driver

import (
	"context"
	"io"
	"path/filepath"
	"strings"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/protocol"
)

type StepSpec struct {
	ID               string
	Name             string
	WorkingDirectory string
	Environment      map[string]string
	Script           string
	Shell            string
	OnProcessStart   func(pid int, pgid int)
}

type StepResult struct {
	ExitCode  int
	OOMKilled bool
	Error     error
}

type JobContext struct {
	JobID          string
	WorkflowName   string
	JobDisplayName string
	WorkspaceDir   string
	TempDir        string
	Container      *protocol.JobContainer
	Environment    map[string]string
	Limits         *config.LimitsConfig
}

type Driver interface {
	Name() string
	PrepareJob(ctx context.Context, job *JobContext) error
	ExecuteStep(ctx context.Context, step *StepSpec, stdout, stderr io.Writer) (*StepResult, error)
	CleanupJob(ctx context.Context) error
}

// Cloneable is an optional interface implemented by stateful drivers so each
// concurrent job receives an isolated instance.
type Cloneable interface {
	Clone() Driver
}

// SanitizeFileComponent replaces characters outside [a-zA-Z0-9_-] with '_' and
// caps length at 64 characters, returning fallback if the result is empty.
func SanitizeFileComponent(s, fallback string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
		if b.Len() >= 64 {
			break
		}
	}
	res := b.String()
	if res == "" {
		if fallback != "" {
			return fallback
		}
		return "item"
	}
	return res
}

// ShellArgs builds the command arguments for invoking scriptPath with shell.
// It passes "-e" only for POSIX shells that support it.
func ShellArgs(shell, scriptPath string) []string {
	if shell == "" {
		shell = "sh"
	}
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(shell, "\\", "/")))
	switch base {
	case "sh", "bash", "dash", "ash", "zsh", "ksh":
		return []string{shell, "-e", scriptPath}
	default:
		return []string{shell, scriptPath}
	}
}
