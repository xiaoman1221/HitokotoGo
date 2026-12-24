package repository

import (
	"context"
	"errors"

	"HitokotoGo/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrLastLoginMethod = errors.New("cannot remove the last login method")

type Users struct{ db *gorm.DB }

func NewUsers(db *gorm.DB) *Users { return &Users{db: db} }

func (r *Users) Create(ctx context.Context, user *model.User) error {
	return r.db.WithContext(ctx).Create(user).Error
}

func (r *Users) ByEmail(ctx context.Context, email string) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *Users) ByUsername(ctx context.Context, username string) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Where("username = ?", username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *Users) ByID(ctx context.Context, id uint) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *Users) CountUsers(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.User{}).Count(&count).Error
	return count, err
}

func (r *Users) List(ctx context.Context) ([]model.User, error) {
	var users []model.User
	err := r.db.WithContext(ctx).Order("id ASC").Find(&users).Error
	return users, err
}

// CreateFirstUser atomically creates a user only when the users table is empty.
func (r *Users) CreateFirstUser(ctx context.Context, user *model.User) (bool, error) {
	created := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.User{}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		if err := tx.Create(user).Error; err != nil {
			return err
		}
		created = true
		return nil
	})
	return created, err
}

func (r *Users) AddFavorite(ctx context.Context, userID uint, uuid string) (bool, error) {
	favorite := model.Favorite{UserID: userID, SentenceUUID: uuid}
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&favorite)
	return result.RowsAffected > 0, result.Error
}

func (r *Users) RemoveFavorite(ctx context.Context, userID uint, uuid string) (bool, error) {
	result := r.db.WithContext(ctx).Where("user_id = ? AND sentence_uuid = ?", userID, uuid).Delete(&model.Favorite{})
	return result.RowsAffected > 0, result.Error
}

func (r *Users) Favorites(ctx context.Context, userID uint) ([]model.Favorite, error) {
	var favorites []model.Favorite
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Find(&favorites).Error
	return favorites, err
}

func (r *Users) FavoriteUUIDs(ctx context.Context, userID uint) ([]string, error) {
	var uuids []string
	err := r.db.WithContext(ctx).Model(&model.Favorite{}).
		Where("user_id = ?", userID).Order("created_at DESC").
		Pluck("sentence_uuid", &uuids).Error
	return uuids, err
}

func (r *Users) FavoriteCount(ctx context.Context, userID uint) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Favorite{}).Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

func (r *Users) Count(ctx context.Context) (users, favorites int64, err error) {
	if err = r.db.WithContext(ctx).Model(&model.User{}).Count(&users).Error; err != nil {
		return 0, 0, err
	}
	if err = r.db.WithContext(ctx).Model(&model.Favorite{}).Count(&favorites).Error; err != nil {
		return 0, 0, err
	}
	return users, favorites, nil
}

func IsNotFound(err error) bool { return errors.Is(err, gorm.ErrRecordNotFound) }
func IsConflict(err error) bool { return errors.Is(err, gorm.ErrDuplicatedKey) }
