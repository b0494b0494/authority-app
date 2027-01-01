package service

import (
	"errors"
	"regexp"

	"authority-app/backend/internal/apperr"
	"authority-app/backend/internal/models"
	"authority-app/backend/internal/util"

	"gorm.io/gorm"
)

// Usernames become OpenFGA user ids, so characters such as "*", "#" and ":" must never get in.
var usernameRE = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

var errCredentials = apperr.New(401, "invalid credentials")

type Auth struct {
	db     *gorm.DB
	tokens *util.Tokens
}

func NewAuth(db *gorm.DB, tokens *util.Tokens) *Auth { return &Auth{db: db, tokens: tokens} }

func (a *Auth) Register(username, password string) error {
	if !usernameRE.MatchString(username) {
		return apperr.New(400, "username must be 3-32 characters of a-z, A-Z, 0-9, '_', '.', '-'")
	}
	if len(password) < 8 || len(password) > 72 { // bcrypt ignores input past 72 bytes
		return apperr.New(400, "password must be 8-72 bytes")
	}
	hash, err := util.HashPassword(password)
	if err != nil {
		return err
	}
	err = a.db.Create(&models.User{Username: username, Password: hash}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return apperr.New(409, "username is taken")
	}
	return err
}

func (a *Auth) Login(username, password string) (string, error) {
	user, err := a.User(username)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", errCredentials
	}
	if err != nil {
		return "", err
	}
	if util.ComparePassword(user.Password, password) != nil {
		return "", errCredentials
	}
	return a.tokens.Issue(user.Username)
}

func (a *Auth) User(username string) (*models.User, error) {
	var user models.User
	if err := a.db.Where("username = ?", username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// Authenticate resolves a bearer token to an existing user.
func (a *Auth) Authenticate(token string) (*models.User, error) {
	name, err := a.tokens.Verify(token)
	if err != nil {
		return nil, errCredentials
	}
	user, err := a.User(name)
	if err != nil {
		return nil, errCredentials
	}
	return user, nil
}
