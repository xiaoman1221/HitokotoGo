package model

import "time"

const (
	RoleUser       = "user"
	RoleSuperAdmin = "super_admin"
)

type User struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	Username     string     `gorm:"size:32;uniqueIndex;not null" json:"username"`
	Email        string     `gorm:"size:254;uniqueIndex;not null" json:"email"`
	PasswordHash string     `gorm:"size:255;not null" json:"-"`
	Role         string     `gorm:"size:32;not null;default:user" json:"role"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Favorites    []Favorite `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"-"`
}

type Favorite struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	UserID       uint      `gorm:"not null;uniqueIndex:idx_user_sentence;index" json:"user_id"`
	SentenceUUID string    `gorm:"size:64;not null;uniqueIndex:idx_user_sentence" json:"sentence_uuid"`
	CreatedAt    time.Time `json:"created_at"`
}

type OAuthAccount struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"not null;uniqueIndex:idx_user_oauth_provider;index" json:"user_id"`
	Provider  string    `gorm:"size:32;not null;uniqueIndex:idx_oauth_identity;uniqueIndex:idx_user_oauth_provider" json:"provider"`
	SocialUID string    `gorm:"size:191;not null;uniqueIndex:idx_oauth_identity" json:"social_uid"`
	UnionID   string    `gorm:"size:191" json:"union_id"`
	Nickname  string    `gorm:"size:191" json:"nickname"`
	Avatar    string    `gorm:"size:512" json:"avatar"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type APIKey struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"not null;uniqueIndex" json:"user_id"`
	KeyHash   string    `gorm:"size:64;not null;uniqueIndex" json:"-"`
	KeyPrefix string    `gorm:"size:16;not null" json:"key_prefix"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Setting struct {
	Key       string    `gorm:"primaryKey;size:128" json:"key"`
	Value     string    `gorm:"type:text;not null" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}
