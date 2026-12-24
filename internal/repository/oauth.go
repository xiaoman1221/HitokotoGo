package repository

import (
	"context"

	"HitokotoGo/internal/model"

	"gorm.io/gorm"
)

func (r *Users) OAuthAccountByProviderUID(ctx context.Context, provider, socialUID string) (*model.OAuthAccount, error) {
	var account model.OAuthAccount
	err := r.db.WithContext(ctx).
		Where("provider = ? AND social_uid = ?", provider, socialUID).
		First(&account).Error
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func (r *Users) CreateOAuthAccount(ctx context.Context, account *model.OAuthAccount) error {
	return r.db.WithContext(ctx).Create(account).Error
}

func (r *Users) OAuthAccountsByUserID(ctx context.Context, userID uint) ([]model.OAuthAccount, error) {
	var accounts []model.OAuthAccount
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("provider ASC").Find(&accounts).Error
	return accounts, err
}

func (r *Users) DeleteOAuthAccount(ctx context.Context, userID uint, provider string) error {
	db := r.db.WithContext(ctx)
	return db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.First(&user, userID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.OAuthAccount{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
			return err
		}
		if user.PasswordHash == "" && count <= 1 {
			return ErrLastLoginMethod
		}
		return tx.Where("user_id = ? AND provider = ?", userID, provider).Delete(&model.OAuthAccount{}).Error
	})
}

func (r *Users) BindOAuthAccount(ctx context.Context, account *model.OAuthAccount) error {
	return r.db.WithContext(ctx).Create(account).Error
}

func (r *Users) UpdateOAuthAccountProfile(ctx context.Context, id uint, unionID, nickname, avatar string) error {
	updates := map[string]any{}
	if unionID != "" {
		updates["union_id"] = unionID
	}
	if nickname != "" {
		updates["nickname"] = nickname
	}
	if avatar != "" {
		updates["avatar"] = avatar
	}
	if len(updates) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Model(&model.OAuthAccount{}).Where("id = ?", id).Updates(updates).Error
}

func (r *Users) OAuthProvidersByUserID(ctx context.Context, userID uint) ([]string, error) {
	var providers []string
	err := r.db.WithContext(ctx).Model(&model.OAuthAccount{}).
		Where("user_id = ?", userID).Order("provider ASC").
		Pluck("provider", &providers).Error
	return providers, err
}

func (r *Users) APIKeyByUserID(ctx context.Context, userID uint) (*model.APIKey, error) {
	var key model.APIKey
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&key).Error
	if err != nil {
		return nil, err
	}
	return &key, nil
}

func (r *Users) APIKeyByHash(ctx context.Context, hash string) (*model.APIKey, error) {
	var key model.APIKey
	err := r.db.WithContext(ctx).Where("key_hash = ?", hash).First(&key).Error
	if err != nil {
		return nil, err
	}
	return &key, nil
}

// ReplaceAPIKey replaces the single active API key owned by a user.
func (r *Users) ReplaceAPIKey(ctx context.Context, key *model.APIKey) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", key.UserID).Delete(&model.APIKey{}).Error; err != nil {
			return err
		}
		return tx.Create(key).Error
	})
}

func (r *Users) DeleteAPIKey(ctx context.Context, userID uint) error {
	return r.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&model.APIKey{}).Error
}
