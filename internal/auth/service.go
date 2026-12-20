package auth

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"HitokotoGo/internal/model"
	"HitokotoGo/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("邮箱或密码错误")
	ErrConflict           = errors.New("邮箱或用户名已被使用")
	ErrInvalidInput       = errors.New("注册信息不符合要求")
)

var (
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,24}$`)
	emailPattern    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

type Service struct {
	users  *repository.Users
	tokens *Tokens
}

type User struct {
	ID        uint      `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

func NewService(users *repository.Users, tokens *Tokens) *Service {
	return &Service{users: users, tokens: tokens}
}

func (s *Service) Register(ctx context.Context, username, email, password string) (Session, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	email = strings.ToLower(strings.TrimSpace(email))
	if !usernamePattern.MatchString(username) || !emailPattern.MatchString(email) ||
		utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return Session{}, ErrInvalidInput
	}

	if _, err := s.users.ByEmail(ctx, email); err == nil {
		return Session{}, ErrConflict
	} else if !repository.IsNotFound(err) {
		return Session{}, err
	}
	if _, err := s.users.ByUsername(ctx, username); err == nil {
		return Session{}, ErrConflict
	} else if !repository.IsNotFound(err) {
		return Session{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Session{}, err
	}
	user := &model.User{Username: username, Email: email, PasswordHash: string(hash)}
	if err := s.users.Create(ctx, user); err != nil {
		if repository.IsConflict(err) {
			return Session{}, ErrConflict
		}
		return Session{}, err
	}
	return s.issue(user)
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	user, err := s.users.ByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if repository.IsNotFound(err) {
			return Session{}, ErrInvalidCredentials
		}
		return Session{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return Session{}, ErrInvalidCredentials
	}
	return s.issue(user)
}

func (s *Service) ByID(ctx context.Context, id uint) (User, error) {
	user, err := s.users.ByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	return publicUser(*user), nil
}

func (s *Service) issue(user *model.User) (Session, error) {
	token, expires, err := s.tokens.Issue(user.ID)
	if err != nil {
		return Session{}, err
	}
	return Session{Token: token, ExpiresAt: expires, User: publicUser(*user)}, nil
}

func publicUser(user model.User) User {
	return User{ID: user.ID, Username: user.Username, Email: user.Email, CreatedAt: user.CreatedAt}
}
