package music

// ResourceState is a plugin-neutral local transfer snapshot.
type ResourceState struct {
	Message       string         `json:"message,omitempty"`
	LocalBytes    int64          `json:"localBytes,omitempty"`
	CheckProgress float64        `json:"checkProgress,omitempty"`
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	State         string         `json:"state"`
	Transport     string         `json:"transport,omitempty"`
	Size          int64          `json:"size"`
	Downloaded    int64          `json:"downloaded"`
	Progress      float64        `json:"progress"`
	DownloadRate  int64          `json:"downloadRate"`
	SavePath      string         `json:"savePath"`
	Error         string         `json:"error"`
	Files         []ResourceFile `json:"files"`
}

type ResourceFile struct {
	Streamable bool   `json:"streamable,omitempty"`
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

// Active keeps recovery and verification polling until the real file state is known.
func (s *ResourceState) Active() bool {
	return s != nil && (s.State == "metadata" || s.State == "restoring" || s.State == "checking" || s.State == "downloading")
}
func (s *ResourceState) Preparing() bool {
	return s != nil && (s.State == "metadata" || s.State == "restoring" || s.State == "checking")
}
