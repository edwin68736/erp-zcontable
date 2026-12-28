package models

import "time"

// Permission código único global module.action (ej. companies.view).
type Permission struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	ModuleID uint   `gorm:"not null;index" json:"module_id"`
	Code     string `gorm:"size:120;not null;uniqueIndex" json:"code"`
	Action   string `gorm:"size:50;not null" json:"action"`
	Name     string `gorm:"size:160;not null" json:"name"`
	Group    string `gorm:"column:perm_group;size:80" json:"group,omitempty"`
	// Area área del ERP a la que pertenece el permiso (contabilidad | administracion | estudio); cada permiso es de una sola área.
	Area        string    `gorm:"size:30;not null;default:contabilidad;index" json:"area"`
	SortOrder   int       `gorm:"not null;default:0" json:"sort_order"`
	Description string    `gorm:"type:text" json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	Module *Module `gorm:"foreignKey:ModuleID" json:"module,omitempty"`
}

func (Permission) TableName() string { return "permissions" }
