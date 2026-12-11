package admin

// Version is the admin view of a simulator version and its usage.
type Version struct {
	ID            string  `json:"id"`
	Running       *bool   `json:"running"`
	CPUMillicores *int64  `json:"cpuMillicores,omitempty"`
	MemoryBytes   *int64  `json:"memoryBytes,omitempty"`
	StorageBytes  *uint64 `json:"storageBytes,omitempty"`
}

// Workspace aggregates version, pending upload, and other storage usage.
type Workspace struct {
	Name               string    `json:"name"`
	RunningCount       *int      `json:"runningCount"`
	StorageBytes       *uint64   `json:"storageBytes,omitempty"`
	PendingUploadBytes *uint64   `json:"pendingUploadBytes,omitempty"`
	OtherStorageBytes  *uint64   `json:"otherStorageBytes,omitempty"`
	Versions           []Version `json:"versions"`
}

// User aggregates workspace usage and user-level storage.
type User struct {
	User              string      `json:"user"`
	Login             string      `json:"login,omitempty"`
	StorageBytes      *uint64     `json:"storageBytes,omitempty"`
	OtherStorageBytes *uint64     `json:"otherStorageBytes,omitempty"`
	Workspaces        []Workspace `json:"workspaces"`
	Error             bool        `json:"error,omitempty"`
}

// Storage describes the mounted data filesystem.
type Storage struct {
	UsedBytes     uint64 `json:"usedBytes"`
	CapacityBytes uint64 `json:"capacityBytes"`
}

// Response is returned by the admin workspaces endpoint.
type Response struct {
	Storage *Storage `json:"storage,omitempty"`
	Users   []User   `json:"users"`
}

type userStorage struct {
	userBytes          uint64
	workspaceBytes     map[string]uint64
	pendingUploadBytes map[string]uint64
	versionBytes       map[string]map[string]uint64
}

type storageSnapshot struct {
	filesystem *Storage
	users      map[string]*userStorage
}
