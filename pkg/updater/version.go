package updater

import (
	"fmt"
	"os/exec"
	"runtime/debug"
	"strings"
)

// BuildCommit can be injected at build time via:
// -ldflags "-X github.com/Yu-Jack/sim-gui/pkg/updater.BuildCommit=<sha>"
var BuildCommit string

// BuildVersion can be injected at build time via:
// -ldflags "-X github.com/Yu-Jack/sim-gui/pkg/updater.BuildVersion=<tag>"
var BuildVersion string

// CurrentVersion returns the build version if injected via ldflags, falling back
// to "dev-<shortCommit>" when a commit is available, or "dev".
func CurrentVersion() string {
	if v := strings.TrimSpace(BuildVersion); v != "" {
		return v
	}
	if commit, err := resolveCurrentCommit(); err == nil && commit != "" {
		return "dev-" + shortCommit(commit)
	}
	return "dev"
}

func shortCommit(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func resolveCurrentCommit() (string, error) {
	if commit := strings.TrimSpace(BuildCommit); commit != "" {
		return commit, nil
	}

	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" && strings.TrimSpace(setting.Value) != "" {
				return strings.TrimSpace(setting.Value), nil
			}
		}
	}

	cmd := exec.Command("git", "rev-parse", "HEAD")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get current commit: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}
