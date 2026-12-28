package access

import (
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/store"

	"gorm.io/gorm"
)

// Reader acceso a datos de la gestión de accesos.
type Reader interface {
	Companies(ids []uint) ([]companyRow, error)
	UsernameTaken(username string) (bool, error)
	Create(acc *store.ClientAccount, companyIDs []uint, actor *uint, now time.Time) error
	Account(id uint) (*store.ClientAccount, error)
	AccountsOfCompany(companyID uint) ([]accountRow, error)
	CompaniesOf(accountID uint) ([]CompanyDTO, error)
	ActiveSessions(accountID uint, now time.Time) (int, error)
	SetTempPassword(id uint, hash string, expires, now time.Time) error
	Unlock(id uint) error
	Link(accountID, companyID uint, actor *uint, now time.Time) error
	Unlink(accountID, companyID uint) (bool, error)
	RevokeSessions(accountID uint, reason string, now time.Time) error
	SetActive(accountID uint, active bool) error
	Log(row store.ClientAccessLog) error
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

type companyRow struct {
	ID           uint
	RUC          string `gorm:"column:ruc"`
	BusinessName string
}

// Companies empresas existentes, no eliminadas y clientes del estudio entre los ids dados.
func (r *gormReader) Companies(ids []uint) ([]companyRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []companyRow
	err := r.db.Table("companies").Select("id, ruc, business_name").
		Where("id IN ? AND deleted_at IS NULL AND client_type = ?", ids, "estudio").Scan(&rows).Error
	return rows, err
}

func (r *gormReader) UsernameTaken(username string) (bool, error) {
	var n int64
	err := r.db.Unscoped().Model(&store.ClientAccount{}).Where("username = ?", username).Count(&n).Error
	return n > 0, err
}

func (r *gormReader) Create(acc *store.ClientAccount, companyIDs []uint, actor *uint, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(acc).Error; err != nil {
			return err
		}
		for _, id := range companyIDs {
			link := store.ClientAccountCompany{ClientAccountID: acc.ID, CompanyID: id, Active: true, CreatedByUserID: actor, CreatedAt: now}
			if err := tx.Create(&link).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *gormReader) Account(id uint) (*store.ClientAccount, error) {
	var a store.ClientAccount
	found, err := kernel.Take(r.db.Where("id = ?", id), &a)
	if err != nil || !found {
		return nil, err
	}
	return &a, nil
}

type accountRow struct {
	store.ClientAccount
	LinkActive bool
}

// AccountsOfCompany cuentas vinculadas (activa o no) a una empresa.
func (r *gormReader) AccountsOfCompany(companyID uint) ([]accountRow, error) {
	var accs []store.ClientAccount
	err := r.db.Table("client_accounts AS a").Select("a.*").
		Joins("JOIN client_account_companies AS l ON l.client_account_id = a.id").
		Where("l.company_id = ? AND a.deleted_at IS NULL", companyID).Order("a.username ASC").Scan(&accs).Error
	if err != nil {
		return nil, err
	}
	out := make([]accountRow, 0, len(accs))
	for _, a := range accs {
		var link store.ClientAccountCompany
		if _, err := kernel.Take(r.db.Where("client_account_id = ? AND company_id = ?", a.ID, companyID), &link); err != nil {
			return nil, err
		}
		out = append(out, accountRow{ClientAccount: a, LinkActive: link.Active})
	}
	return out, nil
}

func (r *gormReader) CompaniesOf(accountID uint) ([]CompanyDTO, error) {
	var rows []struct {
		ID           uint
		RUC          string `gorm:"column:ruc"`
		BusinessName string
		Active       bool
	}
	err := r.db.Table("client_account_companies AS l").
		Select("co.id AS id, co.ruc AS ruc, co.business_name AS business_name, l.active AS active").
		Joins("JOIN companies AS co ON co.id = l.company_id").
		Where("l.client_account_id = ?", accountID).Order("co.business_name ASC").Scan(&rows).Error
	out := make([]CompanyDTO, 0, len(rows))
	for _, c := range rows {
		out = append(out, CompanyDTO{ID: c.ID, RUC: c.RUC, BusinessName: c.BusinessName, Active: c.Active})
	}
	return out, err
}

func (r *gormReader) ActiveSessions(accountID uint, now time.Time) (int, error) {
	var n int64
	err := r.db.Model(&store.ClientSession{}).Where("client_account_id = ? AND revoked_at IS NULL AND expires_at > ?", accountID, now).Count(&n).Error
	return int(n), err
}

// SetTempPassword pone una clave temporal: obliga a cambiarla, vence en 72 h, limpia bloqueos y cierra TODAS las sesiones.
func (r *gormReader) SetTempPassword(id uint, hash string, expires, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&store.ClientAccount{}).Where("id = ?", id).Updates(map[string]any{
			"password_hash": hash, "must_change_password": true, "temp_password_expires_at": expires,
			"failed_attempts": 0, "locked_until": nil,
		}).Error; err != nil {
			return err
		}
		return tx.Model(&store.ClientSession{}).Where("client_account_id = ? AND revoked_at IS NULL", id).
			Updates(map[string]any{"revoked_at": now, "revoked_reason": "password_reset"}).Error
	})
}

func (r *gormReader) Unlock(id uint) error {
	return r.db.Model(&store.ClientAccount{}).Where("id = ?", id).
		Updates(map[string]any{"failed_attempts": 0, "locked_until": nil}).Error
}

func (r *gormReader) Link(accountID, companyID uint, actor *uint, now time.Time) error {
	var l store.ClientAccountCompany
	found, err := kernel.Take(r.db.Where("client_account_id = ? AND company_id = ?", accountID, companyID), &l)
	if err == nil && !found {
		return r.db.Create(&store.ClientAccountCompany{ClientAccountID: accountID, CompanyID: companyID, Active: true,
			CreatedByUserID: actor, CreatedAt: now}).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&l).Update("active", true).Error
}

func (r *gormReader) Unlink(accountID, companyID uint) (bool, error) {
	res := r.db.Model(&store.ClientAccountCompany{}).Where("client_account_id = ? AND company_id = ?", accountID, companyID).
		Update("active", false)
	return res.RowsAffected > 0, res.Error
}

func (r *gormReader) RevokeSessions(accountID uint, reason string, now time.Time) error {
	return r.db.Model(&store.ClientSession{}).Where("client_account_id = ? AND revoked_at IS NULL", accountID).
		Updates(map[string]any{"revoked_at": now, "revoked_reason": reason}).Error
}

func (r *gormReader) SetActive(accountID uint, active bool) error {
	return r.db.Model(&store.ClientAccount{}).Where("id = ?", accountID).Update("active", active).Error
}

func (r *gormReader) Log(row store.ClientAccessLog) error { return r.db.Create(&row).Error }
