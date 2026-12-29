package models

import (
	"time"

	"gorm.io/gorm"
)

// Tipos de cliente (client_type en BD / JSON).
const (
	CompanyClientTypeEstudio = "estudio" // Cliente contable del estudio
	CompanyClientTypeExterno = "externo" // Registro rápido desde POS (solo ventas)
)

// Tasas IGV vigentes en Perú (valor almacenado en igv_rate).
const (
	CompanyIGVRate18  = "18"
	CompanyIGVRate105 = "10.5"
)

// Régimen tributario SUNAT (valor en tax_regime).
const (
	CompanyTaxRegimeMype    = "mype"
	CompanyTaxRegimeRER     = "rer"
	CompanyTaxRegimeGeneral = "general"
)

// Company representa una empresa cliente del estudio
type Company struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	ClientType   string `gorm:"size:20;not null;default:'estudio';index" json:"client_type"`
	RUC          string `gorm:"size:20;not null;index" json:"ruc"`
	BusinessName string `gorm:"size:255;not null" json:"business_name"` // Razón social
	// Código interno del estudio. Único solo entre empresas ACTIVAS (validado en
	// services/company_service.go, no por constraint de BD) — al desactivar una empresa su
	// código queda libre para asignarse a otra; al reactivarla se revalida contra las activas.
	InternalCode   string     `gorm:"size:50;not null" json:"code"`
	Status         string     `gorm:"size:50;not null;default:'activo'" json:"status"` // Estado del cliente
	TradeName      string     `gorm:"size:255" json:"trade_name"`                      // Nombre comercial (opcional)
	IgvRate        string     `gorm:"size:10" json:"igv_rate"`                         // 18 | 10.5 (% IGV aplicable); vacío = sin configurar
	TaxRegime      string     `gorm:"size:20" json:"tax_regime"`                       // mype | rer | general
	Address        string     `gorm:"size:255" json:"address"`
	Phone          string     `gorm:"size:50" json:"phone"`
	Email          string     `gorm:"size:255" json:"email"`
	ServiceStartAt *time.Time `json:"service_start_at"`
	// Gerente de la empresa y su fecha de nacimiento (control de cumpleaños del área Administración). La fecha es solo
	// día/mes/año (columna date); no sale en el JSON de la empresa: se expone por los endpoints que la necesitan.
	ManagerName      string         `gorm:"size:255" json:"manager_name"`
	ManagerBirthDate *time.Time     `gorm:"type:date" json:"-"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`

	AccountantUserID *uint `gorm:"index" json:"accountant_user_id,omitempty"`
	SupervisorUserID *uint `gorm:"index" json:"supervisor_user_id,omitempty"`
	AssistantUserID  *uint `gorm:"index" json:"assistant_user_id,omitempty"`

	SubscriptionPlanID    *uint      `gorm:"index" json:"subscription_plan_id,omitempty"`
	BillingCycle          string     `gorm:"size:20" json:"billing_cycle"` // start_month | end_month
	SubscriptionStartedAt *time.Time `json:"subscription_started_at,omitempty"`
	SubscriptionEndedAt   *time.Time `json:"subscription_ended_at,omitempty"`
	SubscriptionActive    bool       `gorm:"not null;default:true" json:"subscription_active"`
	DeclaredBillingAmount *float64   `gorm:"type:decimal(15,2)" json:"declared_billing_amount,omitempty"`
	// DefaultPaymentDocumentType: "rh" (por defecto) o "factura" — mismos valores que
	// TaxSettlementPaymentDocType* (tax_settlement.go). Precarga el select "Tipo de documento de
	// cobro" al crear una liquidación nueva para esta empresa; el usuario sigue pudiendo cambiarlo
	// ahí, esto solo fija el valor inicial.
	DefaultPaymentDocumentType string `gorm:"size:20;not null;default:'rh'" json:"default_payment_document_type"`

	Accountant *User `gorm:"foreignKey:AccountantUserID" json:"accountant,omitempty"`
	Supervisor *User `gorm:"foreignKey:SupervisorUserID" json:"supervisor,omitempty"`
	Assistant  *User `gorm:"foreignKey:AssistantUserID" json:"assistant,omitempty"`

	Contacts         []Contact         `gorm:"foreignKey:CompanyID" json:"contacts,omitempty"`
	Documents        []Document        `gorm:"foreignKey:CompanyID" json:"documents,omitempty"`
	Payments         []Payment         `gorm:"foreignKey:CompanyID" json:"payments,omitempty"`
	SubscriptionPlan *SubscriptionPlan `gorm:"foreignKey:SubscriptionPlanID" json:"subscription_plan,omitempty"`
}

func (Company) TableName() string {
	return "companies"
}
