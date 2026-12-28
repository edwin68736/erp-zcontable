package team

import (
	"miappfiber/clientapi/kernel"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	Assignment(companyID uint) (*assignmentRow, error)
	Profiles(userIDs []uint) (map[uint]profileRow, error)
	AppSettings() (appRow, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

// assignmentRow solo los ids del contador y del asistente; el supervisor es interno y no se lee.
type assignmentRow struct {
	AccountantUserID *uint
	AssistantUserID  *uint
}

func (r *gormReader) Assignment(companyID uint) (*assignmentRow, error) {
	var row assignmentRow
	found, err := kernel.Take(r.db.Table("companies").Select("accountant_user_id, assistant_user_id").
		Where("id = ? AND deleted_at IS NULL", companyID), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

type profileRow struct {
	UserID      uint
	DisplayName string
	RoleLabel   string
	WorkPhone   string
	WorkEmail   string
	PhotoPath   string
}

// Profiles solo perfiles marcados como visibles (consentimiento de cada persona).
func (r *gormReader) Profiles(userIDs []uint) (map[uint]profileRow, error) {
	out := map[uint]profileRow{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []profileRow
	err := r.db.Table("client_team_profiles").
		Select("user_id, display_name, role_label, work_phone, work_email, photo_path").
		Where("user_id IN ? AND visible = ?", userIDs, true).Scan(&rows).Error
	for _, p := range rows {
		out[p.UserID] = p
	}
	return out, err
}

type appRow struct {
	OfficeHoursText string
	WhatsappNumber  string
}

func (r *gormReader) AppSettings() (appRow, error) {
	var row appRow
	err := r.db.Table("client_app_settings").Select("office_hours_text, whatsapp_number").Order("id ASC").Limit(1).Scan(&row).Error
	return row, err
}
