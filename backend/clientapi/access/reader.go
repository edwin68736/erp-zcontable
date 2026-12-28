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
	SearchAccounts(escapedQuery string, page, perPage int) ([]searchRow, int, error)
	StudioCompaniesOf(accountIDs []uint) (map[uint][]CompanyDTO, error)
	ActiveLinks(companyID uint, accountIDs []uint) (map[uint]bool, error)
	Devices(accountID uint, now time.Time) ([]deviceRow, error)
	RevokeDevice(accountID, deviceID uint, now time.Time) (bool, error)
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

type searchRow struct {
	ID       uint
	Username string
	Name     string
	Active   bool
}

// SearchAccounts cuentas no eliminadas cuyo usuario o nombre contiene el texto (ya en minúsculas y con los comodines escapados).
// Solo lee las columnas que el buscador muestra: el hash de la contraseña ni se carga.
func (r *gormReader) SearchAccounts(escapedQuery string, page, perPage int) ([]searchRow, int, error) {
	base := r.db.Model(&store.ClientAccount{})
	if escapedQuery != "" {
		like := "%" + escapedQuery + "%"
		base = base.Where("(LOWER(username) LIKE ? ESCAPE '!' OR LOWER(name) LIKE ? ESCAPE '!')", like, like)
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []searchRow
	err := base.Session(&gorm.Session{}).Select("id, username, name, active").Order("username ASC, id ASC").
		Limit(perPage).Offset((page - 1) * perPage).Scan(&rows).Error
	return rows, int(total), err
}

// StudioCompaniesOf empresas del estudio (no eliminadas) vinculadas a cada cuenta, con el estado de cada vínculo.
func (r *gormReader) StudioCompaniesOf(accountIDs []uint) (map[uint][]CompanyDTO, error) {
	out := map[uint][]CompanyDTO{}
	if len(accountIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		AccountID    uint
		ID           uint
		RUC          string `gorm:"column:ruc"`
		BusinessName string
		Active       bool
	}
	err := r.db.Table("client_account_companies AS l").
		Select("l.client_account_id AS account_id, co.id AS id, co.ruc AS ruc, co.business_name AS business_name, l.active AS active").
		Joins("JOIN companies AS co ON co.id = l.company_id").
		Where("l.client_account_id IN ? AND co.deleted_at IS NULL AND co.client_type = ?", accountIDs, "estudio").
		Order("co.business_name ASC").Scan(&rows).Error
	for _, c := range rows {
		out[c.AccountID] = append(out[c.AccountID], CompanyDTO{ID: c.ID, RUC: c.RUC, BusinessName: c.BusinessName, Active: c.Active})
	}
	return out, err
}

// ActiveLinks cuáles de las cuentas tienen un vínculo ACTIVO con la empresa.
func (r *gormReader) ActiveLinks(companyID uint, accountIDs []uint) (map[uint]bool, error) {
	out := map[uint]bool{}
	if len(accountIDs) == 0 {
		return out, nil
	}
	var ids []uint
	err := r.db.Model(&store.ClientAccountCompany{}).
		Where("company_id = ? AND active = ? AND client_account_id IN ?", companyID, true, accountIDs).
		Pluck("client_account_id", &ids).Error
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

type deviceRow struct {
	ID             uint
	Platform       string
	AppVersion     string
	OSVersion      string
	Label          string
	FirstSeenAt    time.Time
	LastSeenAt     time.Time
	RevokedAt      *time.Time
	ActiveSessions int
}

// Devices dispositivos de la cuenta con sus sesiones vigentes.
func (r *gormReader) Devices(accountID uint, now time.Time) ([]deviceRow, error) {
	var rows []deviceRow
	err := r.db.Table("client_devices AS d").
		Select("d.id AS id, d.platform AS platform, d.app_version AS app_version, d.os_version AS os_version, d.label AS label, "+
			"d.first_seen_at AS first_seen_at, d.last_seen_at AS last_seen_at, d.revoked_at AS revoked_at, "+
			"(SELECT COUNT(*) FROM client_sessions s WHERE s.device_id = d.id AND s.client_account_id = d.client_account_id "+
			"AND s.revoked_at IS NULL AND s.expires_at > ?) AS active_sessions", now).
		Where("d.client_account_id = ?", accountID).Order("d.last_seen_at DESC, d.id DESC").Scan(&rows).Error
	return rows, err
}

// RevokeDevice marca el dispositivo (si aún no lo estaba) y cierra sus sesiones abiertas. found=false si el dispositivo no existe
// o es de otra cuenta.
func (r *gormReader) RevokeDevice(accountID, deviceID uint, now time.Time) (bool, error) {
	found := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var d store.ClientDevice
		ok, err := kernel.Take(tx.Where("id = ? AND client_account_id = ?", deviceID, accountID), &d)
		if err != nil || !ok {
			return err
		}
		found = true
		if d.RevokedAt == nil {
			if err := tx.Model(&store.ClientDevice{}).Where("id = ?", d.ID).Update("revoked_at", now).Error; err != nil {
				return err
			}
		}
		return tx.Model(&store.ClientSession{}).Where("device_id = ? AND client_account_id = ? AND revoked_at IS NULL", d.ID, accountID).
			Updates(map[string]any{"revoked_at": now, "revoked_reason": "device_revoked"}).Error
	})
	return found, err
}
