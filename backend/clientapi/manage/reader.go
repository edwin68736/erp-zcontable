package manage

import (
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/store"

	"gorm.io/gorm"
)

// Reader acceso a datos de la administración.
type Reader interface {
	Settings() (store.ClientAppSettings, error)
	SaveSettings(s store.ClientAppSettings) error
	UserExists(id uint) (bool, error)
	Profiles() ([]profileRow, error)
	Profile(userID uint) (*store.ClientTeamProfile, error)
	SaveProfile(p *store.ClientTeamProfile) error
	DeleteProfile(userID uint) error
	SetPhoto(userID uint, path string, actor *uint, now time.Time) error
	Accounts(documentType string) ([]store.ClientPaymentAccount, error)
	Account(id uint) (*store.ClientPaymentAccount, error)
	SaveAccount(a *store.ClientPaymentAccount) error
	DeleteAccount(id uint) error
	SetQR(id uint, path string, now time.Time) error
	StudioCompanies(ids []uint) (int, error)
	Log(row store.ClientAccessLog) error
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

func (r *gormReader) Settings() (store.ClientAppSettings, error) {
	var s store.ClientAppSettings
	found, err := kernel.Take(r.db.Order("id ASC"), &s)
	if err == nil && !found {
		s = store.ClientAppSettings{OfficeHoursText: store.DefaultOfficeHours}
	}
	return s, err
}

func (r *gormReader) SaveSettings(s store.ClientAppSettings) error {
	if s.ID == 0 {
		return r.db.Create(&s).Error
	}
	return r.db.Save(&s).Error
}

func (r *gormReader) UserExists(id uint) (bool, error) {
	var n int64
	err := r.db.Table("users").Where("id = ? AND deleted_at IS NULL", id).Count(&n).Error
	return n > 0, err
}

type profileRow struct {
	store.ClientTeamProfile
	UserName string
}

func (r *gormReader) Profiles() ([]profileRow, error) {
	var rows []profileRow
	err := r.db.Table("client_team_profiles AS p").
		Select("p.*, u.name AS user_name").
		Joins("LEFT JOIN users AS u ON u.id = p.user_id").
		Order("p.display_name ASC, p.id ASC").Scan(&rows).Error
	return rows, err
}

func (r *gormReader) Profile(userID uint) (*store.ClientTeamProfile, error) {
	var p store.ClientTeamProfile
	found, err := kernel.Take(r.db.Where("user_id = ?", userID), &p)
	if err != nil || !found {
		return nil, err
	}
	return &p, nil
}

func (r *gormReader) SaveProfile(p *store.ClientTeamProfile) error {
	if p.ID == 0 {
		return r.db.Create(p).Error
	}
	return r.db.Save(p).Error
}

func (r *gormReader) DeleteProfile(userID uint) error {
	return r.db.Where("user_id = ?", userID).Delete(&store.ClientTeamProfile{}).Error
}

func (r *gormReader) SetPhoto(userID uint, path string, actor *uint, now time.Time) error {
	return r.db.Model(&store.ClientTeamProfile{}).Where("user_id = ?", userID).
		Updates(map[string]any{"photo_path": path, "updated_by_user_id": actor, "updated_at": now}).Error
}

func (r *gormReader) Accounts(documentType string) ([]store.ClientPaymentAccount, error) {
	q := r.db.Order("document_type ASC, sort_order ASC, id ASC")
	if documentType != "" {
		q = q.Where("document_type = ?", documentType)
	}
	var rows []store.ClientPaymentAccount
	err := q.Find(&rows).Error
	return rows, err
}

func (r *gormReader) Account(id uint) (*store.ClientPaymentAccount, error) {
	var a store.ClientPaymentAccount
	found, err := kernel.Take(r.db.Where("id = ?", id), &a)
	if err != nil || !found {
		return nil, err
	}
	return &a, nil
}

func (r *gormReader) SaveAccount(a *store.ClientPaymentAccount) error {
	if a.ID == 0 {
		return r.db.Create(a).Error
	}
	return r.db.Save(a).Error
}

func (r *gormReader) DeleteAccount(id uint) error {
	return r.db.Where("id = ?", id).Delete(&store.ClientPaymentAccount{}).Error
}

func (r *gormReader) SetQR(id uint, path string, now time.Time) error {
	return r.db.Model(&store.ClientPaymentAccount{}).Where("id = ?", id).
		Updates(map[string]any{"qr_path": path, "updated_at": now}).Error
}

// StudioCompanies cuántas de las empresas dadas existen, no están eliminadas y son clientes del estudio.
func (r *gormReader) StudioCompanies(ids []uint) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var n int64
	err := r.db.Table("companies").Where("id IN ? AND deleted_at IS NULL AND client_type = ?", ids, "estudio").Count(&n).Error
	return int(n), err
}

func (r *gormReader) Log(row store.ClientAccessLog) error { return r.db.Create(&row).Error }
