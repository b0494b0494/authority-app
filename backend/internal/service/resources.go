package service

import (
	"archive/zip"
	"context"
	"io"
	"path"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"authority-app/backend/internal/apperr"
	"authority-app/backend/internal/authz"
	"authority-app/backend/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	MaxUploadBytes = 10 << 20
	maxEntries     = 500
	maxDepth       = 16
	maxPathLen     = 512
)

type Resources struct {
	db  *gorm.DB
	fga authz.Authorizer
}

func NewResources(db *gorm.DB, fga authz.Authorizer) *Resources {
	return &Resources{db: db, fga: fga}
}

// Upload records the directory tree of a zip. Only the central directory is read:
// nothing is extracted, so hostile paths and zip bombs never reach the filesystem.
func (s *Resources) Upload(ctx context.Context, user *models.User, filename string, r io.ReaderAt, size int64) ([]models.Resource, error) {
	if !strings.HasSuffix(strings.ToLower(filename), ".zip") {
		return nil, apperr.New(400, "only zip files are allowed")
	}
	if size > MaxUploadBytes {
		return nil, apperr.New(413, "file is too large")
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, apperr.New(400, "not a valid zip file")
	}
	if len(zr.File) > maxEntries {
		return nil, apperr.New(400, "too many entries in zip")
	}

	rootName := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	rootName = rootName[:len(rootName)-len(".zip")]
	if !validPath(rootName) {
		return nil, apperr.New(400, "invalid zip file name")
	}

	isDir := map[string]bool{"": true}
	for _, f := range zr.File {
		name := strings.TrimSuffix(f.Name, "/")
		if !validPath(name) {
			return nil, apperr.New(400, "zip contains an unsafe path")
		}
		dir := strings.HasSuffix(f.Name, "/")
		for p := name; p != "."; p, dir = path.Dir(p), true {
			if was, seen := isDir[p]; seen && was != dir {
				return nil, apperr.New(400, "zip uses one path as both file and directory")
			}
			isDir[p] = dir
		}
		if len(isDir) > maxEntries {
			return nil, apperr.New(400, "too many entries in zip")
		}
	}

	paths := make([]string, 0, len(isDir))
	for p := range isDir {
		paths = append(paths, p)
	}
	sort.Strings(paths) // a parent always sorts before its children

	ids := map[string]string{}
	var resources []models.Resource
	var tuples []authz.Tuple
	for _, p := range paths {
		res := models.Resource{ID: uuid.NewString(), Type: models.TypeFile, Path: path.Join(rootName, p), UploaderID: user.ID}
		if isDir[p] {
			res.Type = models.TypeDirectory
		}
		ids[p] = res.ID
		if p == "" {
			tuples = append(tuples, authz.Tuple{User: "user:" + user.Username, Relation: "owner", Object: res.Object()})
		} else {
			parent := path.Dir(p)
			if parent == "." {
				parent = ""
			}
			res.ParentID = ids[parent]
			tuples = append(tuples, authz.Tuple{User: "directory:" + res.ParentID, Relation: "parent", Object: res.Object()})
		}
		resources = append(resources, res)
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.CreateInBatches(resources, 100).Error; err != nil {
			return err
		}
		return s.fga.Write(ctx, tuples, nil)
	})
	if err != nil {
		return nil, err
	}
	return resources, nil
}

func validPath(p string) bool {
	if p == "" || len(p) > maxPathLen || !utf8.ValidString(p) || strings.Contains(p, `\`) ||
		path.IsAbs(p) || path.Clean(p) != p || p == "." || p == ".." || strings.HasPrefix(p, "../") ||
		strings.Count(p, "/") >= maxDepth {
		return false
	}
	return strings.IndexFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

// Visible lists the resources the user can read.
func (s *Resources) Visible(ctx context.Context, user *models.User) ([]models.Resource, error) {
	var all []models.Resource
	if err := s.db.WithContext(ctx).Order("path").Find(&all).Error; err != nil {
		return nil, err
	}
	visible := []models.Resource{}
	for _, r := range all {
		ok, err := s.fga.Check(ctx, authz.Tuple{User: "user:" + user.Username, Relation: "reader", Object: r.Object()})
		if err != nil {
			return nil, err
		}
		if ok {
			visible = append(visible, r)
		}
	}
	return visible, nil
}

// Owned returns the resource if the user owns it. A missing resource and one
// owned by someone else give the same error, so ids cannot be probed.
func (s *Resources) Owned(ctx context.Context, user *models.User, id string) (*models.Resource, error) {
	notFound := apperr.New(404, "resource not found or you are not its owner")
	var r models.Resource
	res := s.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&r)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, notFound
	}
	ok, err := s.fga.Check(ctx, authz.Tuple{User: "user:" + user.Username, Relation: "owner", Object: r.Object()})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, notFound
	}
	return &r, nil
}

// Resolve turns an id or a path into an id. Small models copy paths far more
// reliably than ids. Only paths of resources the user owns are matched, and
// callers still check ownership of the result.
func (s *Resources) Resolve(ctx context.Context, user *models.User, ref string) (string, error) {
	var matches []models.Resource
	if err := s.db.WithContext(ctx).Where("path = ?", strings.Trim(ref, "/")).Find(&matches).Error; err != nil {
		return "", err
	}
	var owned []string
	for _, r := range matches {
		ok, err := s.fga.Check(ctx, authz.Tuple{User: "user:" + user.Username, Relation: "owner", Object: r.Object()})
		if err != nil {
			return "", err
		}
		if ok {
			owned = append(owned, r.ID)
		}
	}
	switch len(owned) {
	case 0:
		return ref, nil
	case 1:
		return owned[0], nil
	default:
		return "", apperr.New(409, "several of your resources have that path; use the id from list_resources")
	}
}
