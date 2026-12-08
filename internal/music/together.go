package music

type TogetherMember struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}

type TogetherRoom struct {
	ID        string           `json:"id"`
	CreatorID string           `json:"creatorId"`
	Members   []TogetherMember `json:"members,omitempty"`
}

type TogetherCommand struct {
	Type         string `json:"type"`
	PlayStatus   string `json:"playStatus,omitempty"`
	Progress     int64  `json:"progress"`
	FormerSongID string `json:"formerSongId,omitempty"`
	TargetSongID string `json:"targetSongId,omitempty"`
	ClientSeq    int64  `json:"clientSeq,omitempty"`
	ServerSeq    int64  `json:"serverSeq,omitempty"`
	UserID       string `json:"userId,omitempty"`
}

type TogetherSync struct {
	Command TogetherCommand `json:"command"`
	Tracks  []Track         `json:"tracks,omitempty"`
	Changed bool            `json:"changed,omitempty"`
}

type TogetherSource interface {
	TogetherCreate() (*TogetherRoom, error)
	TogetherJoin(invite string) (*TogetherRoom, error)
	TogetherLeave(roomID string) error
	TogetherStatus() (*TogetherRoom, error)
	TogetherSync(roomID string) (*TogetherSync, error)
	TogetherReport(roomID string, command TogetherCommand) error
	TogetherPlaylist(roomID string, version int64, playMode string, trackIDs []string) error
	TogetherHeartbeat(roomID, songID, playStatus string, progress int64) error
}
