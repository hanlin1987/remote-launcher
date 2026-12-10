package model

type EntryKind string

const (
	KindEXE    EntryKind = "exe"
	KindFile   EntryKind = "file"
	KindFolder EntryKind = "folder"
)

type ClosePolicy string

const (
	CloseNone      ClosePolicy = "none"
	CloseOwned     ClosePolicy = "owned"
	CloseWholeTree ClosePolicy = "tree"
)

type State string

const (
	StateUnknown  State = "unknown"
	StateStopped  State = "stopped"
	StateStarting State = "starting"
	StateRunning  State = "running"
	StateStopping State = "stopping"
	StateError    State = "error"
	StateOffline  State = "offline"
)

type Entry struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	Icon           string      `json:"icon,omitempty"`
	IconName       string      `json:"iconName,omitempty"`
	Kind           EntryKind   `json:"kind"`
	Path           string      `json:"path"`
	Args           []string    `json:"args,omitempty"`
	WorkDir        string      `json:"workDir,omitempty"`
	HideWindow     bool        `json:"hideWindow"`
	SHA256         string      `json:"sha256,omitempty"`
	RequireConfirm bool        `json:"requireConfirm"`
	ClosePolicy    ClosePolicy `json:"closePolicy"`
	Enabled        bool        `json:"enabled"`
}

type Config struct {
	DeviceID   string  `json:"deviceId"`
	ListenAddr string  `json:"listenAddr,omitempty"`
	Broker     string  `json:"broker,omitempty"`
	Secret     string  `json:"secret,omitempty"`
	Entries    []Entry `json:"entries"`
}
