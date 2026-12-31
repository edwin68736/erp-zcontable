package models

import "time"

// Control de Constitución de empresas (fase 5): pausas «esperando al cliente» y umbrales de alerta configurables.

// IncorporationPause periodo en que el expediente espera algo del cliente (DNI, objeto social, pago…). El plazo del estudio no
// cuenta esos días. Una pausa abierta (EndedAt nulo) a la vez por expediente; nada se borra.
type IncorporationPause struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	FileID    uint       `gorm:"not null;index" json:"file_id"`
	Reason    string     `gorm:"size:20;not null" json:"reason"`
	Note      string     `gorm:"size:255" json:"note"`
	StartedAt time.Time  `gorm:"not null" json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
	StartedBy *uint      `json:"started_by,omitempty"`
	EndedBy   *uint      `json:"ended_by,omitempty"`
}

func (IncorporationPause) TableName() string { return "incorporation_pauses" }

// IncorporationSetting umbral numérico del módulo (días). Los que no están guardados usan el valor inicial del código.
type IncorporationSetting struct {
	Key       string    `gorm:"primaryKey;size:30" json:"key"`
	Value     int       `gorm:"not null" json:"value"`
	UpdatedBy *uint     `json:"updated_by,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (IncorporationSetting) TableName() string { return "incorporation_settings" }
