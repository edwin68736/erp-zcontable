package me

import (
	"miappfiber/clientapi/kernel"
	"time"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	Account(id uint) (*AccountDTO, error)
	Companies(accountID uint) ([]CompanyDTO, error)
	Features() (FeaturesDTO, error)
	Sessions(accountID uint, now time.Time) ([]sessionRow, error)
	RevokeSession(accountID uint, sessionID string, now time.Time) (bool, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

type accountRow struct {
	ID                 uint
	Username           string
	Name               string
	MustChangePassword bool
	TermsAcceptedAt    *time.Time
	PrivacyAcceptedAt  *time.Time
}

func (r *gormReader) Account(id uint) (*AccountDTO, error) {
	var row accountRow
	found, err := kernel.Take(r.db.Table("client_accounts").
		Select("id, username, name, must_change_password, terms_accepted_at, privacy_accepted_at").
		Where("id = ? AND deleted_at IS NULL", id), &row)
	if err != nil || !found {
		return nil, err
	}
	return &AccountDTO{ID: row.ID, Username: row.Username, Name: row.Name, MustChangePassword: row.MustChangePassword,
		TermsAccepted: row.TermsAcceptedAt != nil && row.PrivacyAcceptedAt != nil}, nil
}

type companyRow struct {
	ID           uint
	RUC          string `gorm:"column:ruc"`
	BusinessName string
	TradeName    string
}

func (r *gormReader) Companies(accountID uint) ([]CompanyDTO, error) {
	var rows []companyRow
	err := r.db.Table("client_account_companies AS acc").
		Select("co.id AS id, co.ruc AS ruc, co.business_name AS business_name, co.trade_name AS trade_name").
		Joins("JOIN companies AS co ON co.id = acc.company_id").
		Where("acc.client_account_id = ? AND acc.active = ?", accountID, true).
		Where("co.deleted_at IS NULL AND co.client_type = ? AND co.status <> ?", "estudio", "inactivo").
		Order("co.business_name ASC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]CompanyDTO, 0, len(rows))
	for _, c := range rows {
		out = append(out, CompanyDTO{ID: c.ID, RUC: c.RUC, BusinessName: c.BusinessName, TradeName: c.TradeName})
	}
	return out, nil
}

type settingsRow struct {
	AssistantEnabled  bool
	IndicatorsEnabled bool
}

func (r *gormReader) Features() (FeaturesDTO, error) {
	var row settingsRow
	err := r.db.Table("client_app_settings").Select("assistant_enabled, indicators_enabled").Order("id ASC").Limit(1).Scan(&row).Error
	return FeaturesDTO{AssistantEnabled: row.AssistantEnabled, IndicatorsEnabled: row.IndicatorsEnabled}, err
}

type sessionRow struct {
	ID         string
	Label      string
	Platform   string
	AppVersion string
	CreatedAt  time.Time
	LastUsedAt time.Time
}

func (r *gormReader) Sessions(accountID uint, now time.Time) ([]sessionRow, error) {
	var rows []sessionRow
	err := r.db.Table("client_sessions AS s").
		Select("s.id AS id, d.label AS label, d.platform AS platform, d.app_version AS app_version, s.created_at AS created_at, s.last_used_at AS last_used_at").
		Joins("LEFT JOIN client_devices AS d ON d.id = s.device_id").
		Where("s.client_account_id = ? AND s.revoked_at IS NULL AND s.expires_at > ?", accountID, now).
		Order("s.last_used_at DESC").Scan(&rows).Error
	return rows, err
}

// RevokeSession cierra una sesión PROPIA; false si no existe o es de otra cuenta.
func (r *gormReader) RevokeSession(accountID uint, sessionID string, now time.Time) (bool, error) {
	res := r.db.Table("client_sessions").
		Where("id = ? AND client_account_id = ? AND revoked_at IS NULL", sessionID, accountID).
		Updates(map[string]any{"revoked_at": now, "revoked_reason": "revoked_by_user"})
	return res.RowsAffected == 1, res.Error
}
