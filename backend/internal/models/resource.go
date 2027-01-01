package models

import "time"

const (
	TypeDirectory = "directory"
	TypeFile      = "file"
)

// Resource is a directory or file from an uploaded zip. File contents are not stored.
type Resource struct {
	ID         string `gorm:"primaryKey" json:"id"` // random UUID, never derived from user input
	Type       string `json:"type"`
	Path       string `json:"path"`
	ParentID   string `json:"parent_id,omitempty"`
	UploaderID uint   `json:"-"`
}

// Object is the OpenFGA object name.
func (r Resource) Object() string { return r.Type + ":" + r.ID }

const (
	ActionGrant  = "grant"
	ActionRevoke = "revoke"

	StatusPending  = "pending"
	StatusApplied  = "applied"
	StatusRejected = "rejected"
)

// Proposal is a permission change suggested by the agent. Nothing changes until its requester approves it.
type Proposal struct {
	ID          string    `gorm:"primaryKey" json:"id"`
	RequesterID uint      `gorm:"index" json:"-"`
	Action      string    `json:"action"`
	TargetUser  string    `json:"username"`
	Relation    string    `json:"relation"`
	ResourceID  string    `json:"resource_id"`
	Path        string    `json:"path"`
	Reason      string    `json:"reason"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}
