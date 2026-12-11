package admin

type Version struct {
	ID            string `json:"id"`
	Running       *bool  `json:"running"`
	CPUMillicores *int64 `json:"cpuMillicores,omitempty"`
	MemoryBytes   *int64 `json:"memoryBytes,omitempty"`
}

type Workspace struct {
	Name         string    `json:"name"`
	RunningCount *int      `json:"runningCount"`
	Versions     []Version `json:"versions"`
}

type User struct {
	User       string      `json:"user"`
	Login      string      `json:"login,omitempty"`
	Workspaces []Workspace `json:"workspaces"`
	Error      bool        `json:"error,omitempty"`
}
