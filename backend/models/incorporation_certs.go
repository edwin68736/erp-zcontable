package models

import "time"

// Constitución de empresas, fase 4: paquetes de certificados digitales y certificados enlazados al expediente (hoja CERTIFICADOS P1).
// Diseño: docs/constitucion-empresas-analisis-y-diseno-2026-12-29.md (sección 5).

// IncorporationCertPackage paquete de certificados comprado por el estudio (50–100 certificados, vigencia de 90 días desde la compra).
type IncorporationCertPackage struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Number    int       `gorm:"not null;uniqueIndex" json:"number"`
	StartedAt time.Time `gorm:"type:date;not null" json:"-"`
	ValidDays int       `gorm:"not null;default:90" json:"valid_days"`
	Total     int       `gorm:"not null" json:"total"`
	Notes     string    `gorm:"size:255" json:"notes"`
	CreatedBy *uint     `json:"created_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (IncorporationCertPackage) TableName() string { return "incorporation_cert_packages" }

// IncorporationCertificate un certificado digital de un socio de un expediente SAC-S. No se borra: se anula con motivo
// (un pedido duplicado o revocado libera el cupo del paquete pero queda en el historial).
type IncorporationCertificate struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	PackageID   uint       `gorm:"not null;index" json:"package_id"`
	FileID      uint       `gorm:"not null;index" json:"file_id"`
	PartnerID   *uint      `gorm:"index" json:"partner_id,omitempty"`
	OrderNumber string     `gorm:"size:30;index" json:"order_number"` // n.º de pedido (PD2026…)
	RequestedAt time.Time  `gorm:"type:date;not null" json:"-"`
	Status      string     `gorm:"size:15;not null;default:'pendiente'" json:"status"` // pendiente | ok | no_realizado
	ValidatedAt *time.Time `gorm:"type:date" json:"-"`
	Downloaded  bool       `gorm:"not null;default:false" json:"downloaded"`
	Extra       bool       `gorm:"not null;default:false" json:"extra"` // certificado adicional (S/ 50 al cliente)
	Notes       string     `gorm:"size:255" json:"notes"`
	CreatedBy   *uint      `json:"created_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	VoidedAt    *time.Time `gorm:"index" json:"voided_at,omitempty"`
	VoidedBy    *uint      `json:"voided_by,omitempty"`
	VoidReason  string     `gorm:"size:255" json:"void_reason,omitempty"`
}

func (IncorporationCertificate) TableName() string { return "incorporation_certificates" }
