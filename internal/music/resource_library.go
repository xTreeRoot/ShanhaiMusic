package music

// ResourceLibraryRequest is a generic operation on a plugin-owned resource library.
// Playback positions and durations use milliseconds, like Track.Duration.
type ResourceLibraryRequest struct {
	Action        string `json:"action,omitempty"`
	ID            string `json:"id,omitempty"`
	ResourceID    string `json:"resourceId,omitempty"`
	FileIndex     *int   `json:"fileIndex,omitempty"`
	FileIndices   []int  `json:"fileIndices,omitempty"`
	Name          string `json:"name,omitempty"`
	URL           string `json:"url,omitempty"`
	Query         string `json:"query,omitempty"`
	Offset        int    `json:"offset,omitempty"`
	MediaType     string `json:"mediaType,omitempty"`
	Sort          string `json:"sort,omitempty"`
	Source        string `json:"source,omitempty"`
	HideNoSeeders bool   `json:"hideNoSeeders,omitempty"`
	Position      *int64 `json:"position,omitempty"`
	Duration      *int64 `json:"duration,omitempty"`
	Track         *Track `json:"track,omitempty"`
}

type ResourceSearchHistory struct {
	ID    string `json:"id"`
	Query string `json:"query"`
	Label string `json:"label"`
	At    int64  `json:"at"`
}

type ResourceFolder struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	CreatedAt int64   `json:"createdAt"`
	Resources []Track `json:"resources"`
}

type ResourcePlayback struct {
	ID         string `json:"id"`
	ResourceID string `json:"resourceId"`
	FileIndex  int    `json:"fileIndex"`
	Track      Track  `json:"track"`
	MediaType  string `json:"mediaType"`
	Position   int64  `json:"position"`
	Duration   int64  `json:"duration"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type ResourceSearchSource struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Count int    `json:"count"`
}

type ResourceLibrary struct {
	SearchHistory         []ResourceSearchHistory `json:"searchHistory"`
	Favorites             []Track                 `json:"favorites"`
	Folders               []ResourceFolder        `json:"folders"`
	PlaybackHistory       []ResourcePlayback      `json:"playbackHistory"`
	UndoAvailable         bool                    `json:"undoAvailable"`
	SupportsFileSelection bool                    `json:"supportsFileSelection"`
	SearchResult          *SearchResult           `json:"searchResult,omitempty"`
	Playable              *Track                  `json:"playable,omitempty"`
	Queue                 []Track                 `json:"queue,omitempty"`
	Downloads             []ResourceDownloadEntry `json:"downloads,omitempty"`
}

type ResourceDownloadEntry struct {
	Resource Track         `json:"resource"`
	State    ResourceState `json:"state"`
}

// ResourceLibrarySource is independent of an information provider or BT engine.
type ResourceLibrarySource interface {
	ResourceLibrary(ResourceLibraryRequest) (*ResourceLibrary, error)
}
