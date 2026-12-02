package music

// ResourceState is a plugin-neutral local transfer snapshot.
type ResourceState struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	State        string         `json:"state"`
	Transport    string         `json:"transport,omitempty"`
	Size         int64          `json:"size"`
	Downloaded   int64          `json:"downloaded"`
	Progress     float64        `json:"progress"`
	DownloadRate int64          `json:"downloadRate"`
	SavePath     string         `json:"savePath"`
	Error        string         `json:"error"`
	Files        []ResourceFile `json:"files"`
}

type ResourceFile struct {
	MediaType  string `json:"mediaType,omitempty"`
	URL        string `json:"url,omitempty"`
	Index      int    `json:"index"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Downloaded int64  `json:"downloaded"`
	Path       string `json:"path"`
}

// ResourceSource lets plugins expose transfer actions without host platform IDs.
type ResourceSource interface {
	ResourceAction(id, action string) (*ResourceState, error)
}
