package core

import (
	"os"
	"strconv"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/docker"
	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/store"
	"github.com/Yu-Jack/sim-gui/pkg/updater"
)

const DefaultExecCacheMaxMB = 128

// Deps holds shared runtime dependencies used by all API handler subpackages.
type Deps struct {
	Store     store.Storage
	DataDir   string
	Docker    *docker.Client
	Cleaner   *docker.Cleaner
	Updater   *updater.Updater
	ExecCache *executor.ExecCache
}

func ParseExecCacheMaxBytes() int64 {
	raw := strings.TrimSpace(os.Getenv("SIM_GUI_CACHE_MAX_MB"))
	if raw == "" {
		return DefaultExecCacheMaxMB * 1024 * 1024
	}
	mb, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || mb < 0 {
		return DefaultExecCacheMaxMB * 1024 * 1024
	}
	return mb * 1024 * 1024
}
