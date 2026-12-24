package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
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
	ErrSetupRequired      = errors.New("请先完成系统初始化")
	ErrSetupCompleted     = errors.New("系统已完成初始化")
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
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

type OAuthIdentity struct {
	Provider  string
	SocialUID string
	UnionID   string
	Nickname  string
	Avatar    string
}

func NewService(users *repository.Users, tokens *Tokens) *Service {
	return &Service{users: users, tokens: tokens}
}

func normalizeCredentials(username, email, password string) (string, string, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	email = strings.ToLower(strings.TrimSpace(email))
	if !usernamePattern.MatchString(username) || !emailPattern.MatchString(email) ||
		utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return "", "", ErrInvalidInput
	}
	return username, email, nil
}

func (s *Service) ensureIdentityAvailable(ctx context.Context, username, email string) error {
	if _, err := s.users.ByEmail(ctx, email); err == nil {
		return ErrConflict
	} else if !repository.IsNotFound(err) {
		return err
	}
	if _, err := s.users.ByUsername(ctx, username); err == nil {
		return ErrConflict
	} else if !repository.IsNotFound(err) {
		return err
	}
	return nil
}

func (s *Service) Register(ctx context.Context, username, email, password string) (Session, error) {
	username, email, err := normalizeCredentials(username, email, password)
	if err != nil {
		return Session{}, err
	}
	count, err := s.users.CountUsers(ctx)
	if err != nil {
		return Session{}, err
	}
	if count == 0 {
		return Session{}, ErrSetupRequired
	}
	if err := s.ensureIdentityAvailable(ctx, username, email); err != nil {
		return Session{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Session{}, err
	}
	user := &model.User{Username: username, Email: email, PasswordHash: string(hash), Role: model.RoleUser}
	if err := s.users.Create(ctx, user); err != nil {
		if repository.IsConflict(err) {
			return Session{}, ErrConflict
		}
		return Session{}, err
	}
	return s.issue(user)
}

// Setup creates the very first account as the super administrator.
func (s *Service) Setup(ctx context.Context, username, email, password string) (Session, error) {
	username, email, err := normalizeCredentials(username, email, password)
	if err != nil {
		return Session{}, err
	}
	count, err := s.users.CountUsers(ctx)
	if err != nil {
		return Session{}, err
	}
	if count > 0 {
		return Session{}, ErrSetupCompleted
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Session{}, err
	}
	user := &model.User{Username: username, Email: email, PasswordHash: string(hash), Role: model.RoleSuperAdmin}
	created, err := s.users.CreateFirstUser(ctx, user)
	if err != nil {
		if repository.IsConflict(err) {
			return Session{}, ErrConflict
		}
		return Session{}, err
	}
	if !created {
		return Session{}, ErrSetupCompleted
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
	if user.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return Session{}, ErrInvalidCredentials
	}
	return s.issue(user)
}

// LoginOAuth finds or provisions the local account bound to a third-party
// identity and issues a normal HitokotoGo JWT session.
func (s *Service) LoginOAuth(ctx context.Context, identity OAuthIdentity) (Session, error) {
	provider := strings.ToLower(strings.TrimSpace(identity.Provider))
	socialUID := strings.TrimSpace(identity.SocialUID)
	if provider == "" || socialUID == "" {
		return Session{}, ErrInvalidInput
	}
	identity.Provider = provider
	identity.SocialUID = socialUID

	account, err := s.users.OAuthAccountByProviderUID(ctx, provider, socialUID)
	if err == nil {
		user, lookupErr := s.users.ByID(ctx, account.UserID)
		if lookupErr == nil {
			_ = s.users.UpdateOAuthAccountProfile(ctx, account.ID, identity.UnionID, identity.Nickname, identity.Avatar)
			return s.issue(user)
		}
		if !repository.IsNotFound(lookupErr) {
			return Session{}, lookupErr
		}
	} else if !repository.IsNotFound(err) {
		return Session{}, err
	}

	count, err := s.users.CountUsers(ctx)
	if err != nil {
		return Session{}, err
	}
	if count == 0 {
		return Session{}, ErrSetupRequired
	}

	sum := sha256.Sum256([]byte(provider + ":" + socialUID))
	digest := hex.EncodeToString(sum[:])
	base := sanitizeProvider(provider)
	username := base + "_" + digest[:12]
	email := base + "_" + digest[:12] + "@oauth.local"

	user := &model.User{
		Username: username, Email: email, PasswordHash: "", Role: model.RoleUser,
	}
	if err := s.users.Create(ctx, user); err != nil {
		if !repository.IsConflict(err) {
			return Session{}, err
		}
		suffix := make([]byte, 2)
		_, _ = rand.Read(suffix)
		username = base + "_" + digest[:12] + hex.EncodeToString(suffix)
		email = base + "_" + digest[:12] + hex.EncodeToString(suffix) + "@oauth.local"
		user = &model.User{Username: username, Email: email, PasswordHash: "", Role: model.RoleUser}
		if retryErr := s.users.Create(ctx, user); retryErr != nil {
			if repository.IsConflict(retryErr) {
				return Session{}, ErrConflict
			}
			return Session{}, retryErr
		}
	}

	account = &model.OAuthAccount{
		UserID: user.ID, Provider: provider, SocialUID: socialUID,
		UnionID: identity.UnionID, Nickname: identity.Nickname, Avatar: identity.Avatar,
	}
	if err := s.users.CreateOAuthAccount(ctx, account); err != nil {
		if repository.IsConflict(err) {
			existing, lookupErr := s.users.OAuthAccountByProviderUID(ctx, provider, socialUID)
			if lookupErr == nil {
				boundUser, userErr := s.users.ByID(ctx, existing.UserID)
				if userErr == nil {
					return s.issue(boundUser)
				}
			}
		}
		return Session{}, err
	}
	return s.issue(user)
}

func sanitizeProvider(provider string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(provider) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			builder.WriteRune(r)
		}
	}
	value := builder.String()
	if value == "" {
		value = "oauth"
	}
	if len(value) > 10 {
		value = value[:10]
	}
	return value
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
	role := user.Role
	if role == "" {
		role = model.RoleUser
	}
	return User{ID: user.ID, Username: user.Username, Email: user.Email, Role: role, CreatedAt: user.CreatedAt}
}
