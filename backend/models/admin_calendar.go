package models

import (
	"time"

	"gorm.io/gorm"
)

// AdminCalendarEvent evento del calendario del área Administración. Es independiente del calendario contable
// (FinanceCalendar): tiene sus propias tablas, permisos y pantallas.
type AdminCalendarEvent struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `gorm:"size:200;not null" json:"title"`
	Description string    `gorm:"type:text" json:"description"`
	EventDate   time.Time `gorm:"type:date;not null;index" json:"-"`
	// StartTime / EndTime "HH:MM"; vacíos = todo el día.
	StartTime string `gorm:"size:5" json:"start_time"`
	EndTime   string `gorm:"size:5" json:"end_time"`
	// Color: nombre de la paleta del front (green, blue, amber, red, violet, slate).
	Color     string         `gorm:"size:20;not null;default:'green'" json:"color"`
	CreatedBy *uint          `gorm:"index" json:"created_by,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (AdminCalendarEvent) TableName() string { return "admin_calendar_events" }
