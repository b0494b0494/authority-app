package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"authority-app/backend/internal/apperr"
	"authority-app/backend/internal/authz"
	"authority-app/backend/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const maxReasonLen = 300

type Grant struct {
	Username string `json:"username"`
	Relation string `json:"relation"`
}

type Change struct {
	Action     string `json:"action"`
	Username   string `json:"username"`
	Relation   string `json:"relation"`
	ResourceID string `json:"resource_id"`
	Reason     string `json:"reason"`
}

// Permissions changes grants only through proposals that their requester approves.
type Permissions struct {
	db        *gorm.DB
	fga       authz.Authorizer
	resources *Resources
}

func NewPermissions(db *gorm.DB, fga authz.Authorizer, resources *Resources) *Permissions {
	return &Permissions{db: db, fga: fga, resources: resources}
}

// Grants lists the direct grants on a resource. Owners only.
func (s *Permissions) Grants(ctx context.Context, user *models.User, resourceID string) ([]Grant, error) {
	r, err := s.resources.Owned(ctx, user, resourceID)
	if err != nil {
		return nil, err
	}
	tuples, err := s.fga.Direct(ctx, r.Object())
	if err != nil {
		return nil, err
	}
	grants := []Grant{}
	for _, t := range tuples {
		if name, ok := strings.CutPrefix(t.User, "user:"); ok {
			grants = append(grants, Grant{Username: name, Relation: t.Relation})
		}
	}
	return grants, nil
}

// validate checks a change against the current state. It runs when a proposal is
// created and again when it is applied, because permissions may have moved.
func (s *Permissions) validate(ctx context.Context, user *models.User, c Change) (*models.Resource, authz.Tuple, error) {
	var none authz.Tuple
	if c.Action != models.ActionGrant && c.Action != models.ActionRevoke {
		return nil, none, apperr.New(400, "action must be grant or revoke")
	}
	if c.Relation != "reader" && c.Relation != "writer" && c.Relation != "owner" {
		return nil, none, apperr.New(400, "relation must be reader, writer or owner")
	}
	r, err := s.resources.Owned(ctx, user, c.ResourceID)
	if err != nil {
		return nil, none, err
	}
	var count int64
	if err := s.db.WithContext(ctx).Model(&models.User{}).Where("username = ?", c.Username).Count(&count).Error; err != nil {
		return nil, none, err
	}
	if count == 0 {
		return nil, none, apperr.New(404, "no such user")
	}
	t := authz.Tuple{User: "user:" + c.Username, Relation: c.Relation, Object: r.Object()}
	has, err := s.fga.HasDirect(ctx, t)
	if err != nil {
		return nil, none, err
	}
	switch {
	case c.Action == models.ActionGrant && has:
		return nil, none, apperr.New(409, "that grant already exists")
	case c.Action == models.ActionRevoke && !has:
		return nil, none, s.noDirectGrant(ctx, user, c, r)
	case c.Action == models.ActionRevoke && c.Username == user.Username && c.Relation == "owner":
		return nil, none, apperr.New(409, "you cannot revoke your own ownership")
	}
	return r, t, nil
}

// noDirectGrant explains a revoke that has nothing to remove. If the grant sits on
// a parent the user also owns, it names that resource so the caller can retry.
// It never retargets the revoke itself: removing a parent's grant affects more.
func (s *Permissions) noDirectGrant(ctx context.Context, user *models.User, c Change, r *models.Resource) error {
	msg := "no direct " + c.Relation + " grant for " + c.Username + " on " + r.Path
	for id := r.ParentID; id != ""; {
		parent, err := s.resources.Owned(ctx, user, id)
		var denied *apperr.Error
		if errors.As(err, &denied) {
			break // not the user's to inspect
		}
		if err != nil {
			return err
		}
		has, err := s.fga.HasDirect(ctx, authz.Tuple{User: "user:" + c.Username, Relation: c.Relation, Object: parent.Object()})
		if err != nil {
			return err
		}
		if has {
			return apperr.New(409, msg+". The grant is on the parent "+parent.Path+
				". To remove it, call propose_change again with resource_id \""+parent.Path+"\".")
		}
		id = parent.ParentID
	}
	return apperr.New(409, msg)
}

func (s *Permissions) Propose(ctx context.Context, user *models.User, c Change) (*models.Proposal, error) {
	r, _, err := s.validate(ctx, user, c)
	if err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(c.Reason) > maxReasonLen {
		c.Reason = string([]rune(c.Reason)[:maxReasonLen])
	}
	p := &models.Proposal{
		ID: uuid.NewString(), RequesterID: user.ID, Action: c.Action, TargetUser: c.Username,
		Relation: c.Relation, ResourceID: r.ID, Path: r.Path, Reason: c.Reason, Status: models.StatusPending,
	}
	return p, s.db.WithContext(ctx).Create(p).Error
}

func (s *Permissions) Pending(ctx context.Context, user *models.User) ([]models.Proposal, error) {
	out := []models.Proposal{}
	err := s.db.WithContext(ctx).Where("requester_id = ? AND status = ?", user.ID, models.StatusPending).
		Order("created_at").Find(&out).Error
	return out, err
}

// Decide applies or rejects a pending proposal. A proposal can be decided once.
func (s *Permissions) Decide(ctx context.Context, user *models.User, id string, approve bool) error {
	var p models.Proposal
	err := s.db.WithContext(ctx).Where("id = ? AND requester_id = ?", id, user.ID).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperr.New(404, "proposal not found")
	}
	if err != nil {
		return err
	}

	status := models.StatusRejected
	if approve {
		status = models.StatusApplied
	}
	// Claim the proposal first so that concurrent requests cannot apply it twice.
	claim := s.db.WithContext(ctx).Model(&models.Proposal{}).
		Where("id = ? AND status = ?", p.ID, models.StatusPending).Update("status", status)
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected != 1 {
		return apperr.New(409, "proposal was already decided")
	}
	if !approve {
		return nil
	}
	if err := s.apply(ctx, user, p); err != nil {
		// Give the claim back so that the requester can retry or reject it.
		back := s.db.Model(&models.Proposal{}).Where("id = ?", p.ID).Update("status", models.StatusPending)
		return errors.Join(err, back.Error)
	}
	return nil
}

func (s *Permissions) apply(ctx context.Context, user *models.User, p models.Proposal) error {
	_, t, err := s.validate(ctx, user, Change{Action: p.Action, Username: p.TargetUser, Relation: p.Relation, ResourceID: p.ResourceID})
	if err != nil {
		return err
	}
	if p.Action == models.ActionGrant {
		return s.fga.Write(ctx, []authz.Tuple{t}, nil)
	}
	return s.fga.Write(ctx, nil, []authz.Tuple{t})
}
