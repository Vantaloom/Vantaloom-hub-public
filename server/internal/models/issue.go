package models

import "time"

// Issue is a user-submitted feedback item (问题反馈) tracked on a kanban-style
// board. Status flows pending → preparing → done (or noplan). SubmitterName is
// only populated for the admin list (LEFT JOIN users.name); for a user's own
// list it is left empty.
type Issue struct {
	ID            string `json:"id"`
	UserID        string `json:"userId"`
	SubmitterName string `json:"submitterName"`
	// MachineID is the machine that submitted it with a machine-bound token
	// ("" for ordinary submissions); MachineName is filled for the admin board.
	MachineID   string    `json:"machineId,omitempty"`
	MachineName string    `json:"machineName,omitempty"`
	Title       string    `json:"title"`
	Type        string    `json:"type"` // bug | feature | billing | other
	Content     string    `json:"content"`
	Status      string    `json:"status"` // pending | preparing | done | noplan
	SortOrder   int       `json:"sortOrder"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	// Images holds metadata (never the raw bytes) for any attached image
	// uploads. Always non-nil so the JSON is `[]`, not `null`.
	Images []IssueImageMeta `json:"images"`
	// Attachments holds metadata for attached text files (e.g. an exported
	// conversation excerpt, error logs). Bytes are served separately via
	// GET /api/issues/{id}/attachments/{attachmentId}. Always non-nil.
	Attachments []IssueAttachmentMeta `json:"attachments"`
}

// IssueAttachmentMeta is the metadata for an attached text file.
type IssueAttachmentMeta struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Mime     string `json:"mime"`
	Size     int    `json:"size"`
}

// IssueImageMeta is the lightweight metadata for an attached image. The bytes
// themselves are served separately via GET /api/issues/{id}/images/{imageId}.
type IssueImageMeta struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Mime     string `json:"mime"`
}

// IssueComment is one user/admin reply in an issue conversation.
type IssueComment struct {
	ID         string    `json:"id"`
	IssueID    string    `json:"issueId"`
	UserID     string    `json:"userId"`
	AuthorName string    `json:"authorName"`
	Admin      bool      `json:"admin"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"createdAt"`
}
