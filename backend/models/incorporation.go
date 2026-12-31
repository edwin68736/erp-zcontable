package models

import (
	"time"

	"gorm.io/gorm"
)

// Constitución de empresas (área Administración): reemplaza el Excel «CONTROL CONSTITUCIONES». Una fila del Excel es un
// expediente; las etapas de cada plan son DATOS (IncorporationStageDef), no columnas, de modo que el estudio puede
// cambiar el recorrido de un servicio sin tocar la base. Diseño: docs/constitucion-empresas-analisis-y-diseno-2026-12-29.md.

const (
	IncorporationStatusEnCurso    = "en_curso"
	IncorporationStatusTerminado  = "terminado"
	IncorporationStatusAbandonado = "abandonado"
	IncorporationStatusAnulado    = "anulado"

	IncorporationKindConstitucion = "constitucion"
	IncorporationKindModificacion = "modificacion" // trámite sobre una empresa ya constituida (la empresa del ERP es obligatoria)

	// Tipos de dato de una etapa (cómo se edita y se valida su celda).
	StageKindStatus = "status" // lista cerrada de valores (Options)
	StageKindText   = "text"
	StageKindNumber = "number"
	StageKindDate   = "date"
)

// IncorporationPlan servicio que ofrece el estudio (SAC-S virtual, Independiente AQP…). Code es el prefijo del correlativo.
type IncorporationPlan struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Code        string    `gorm:"size:4;not null;uniqueIndex" json:"code"`
	Name        string    `gorm:"size:120;not null" json:"name"`
	Scope       string    `gorm:"size:255" json:"scope"`
	SocietyType string    `gorm:"size:10" json:"society_type"` // tipo de sociedad por defecto (SACS, SAC, EIRL, SRL)
	Kind        string    `gorm:"size:15;not null;default:'constitucion'" json:"kind"` // constitucion | modificacion
	NextNumber  int       `gorm:"not null;default:1" json:"next_number"`
	Active      bool      `gorm:"not null;default:false" json:"active"`
	Sort        int       `gorm:"not null;default:0" json:"sort"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (IncorporationPlan) TableName() string { return "incorporation_plans" }

// IncorporationStageDef una columna del recorrido de un plan, en orden. Si Field no está vacío, la celda no guarda un valor
// de etapa sino que edita ese campo del expediente (capital, ruc, finished_at…): así el orden de la grilla es también un dato.
type IncorporationStageDef struct {
	ID       uint     `gorm:"primaryKey" json:"id"`
	PlanID   uint     `gorm:"not null;uniqueIndex:idx_inc_stage_key,priority:1" json:"plan_id"`
	Key      string   `gorm:"size:40;not null;uniqueIndex:idx_inc_stage_key,priority:2" json:"key"`
	Name     string   `gorm:"size:80;not null" json:"name"`
	Kind     string   `gorm:"size:10;not null;default:'status'" json:"kind"`
	Options  []string `gorm:"serializer:json" json:"options"`
	Field    string   `gorm:"size:30" json:"field"`
	Required bool     `gorm:"not null;default:false" json:"required"`
	Sort     int      `gorm:"not null;default:0" json:"sort"`
	Active   bool     `gorm:"not null;default:true" json:"active"`
}

func (IncorporationStageDef) TableName() string { return "incorporation_stage_defs" }

// IncorporationApplicant persona que pide el servicio. Todavía no hay empresa (el RUC llega al final), por eso es un
// registro propio y reutilizable: un mismo solicitante puede tener varios expedientes (constitución, modificaciones…).
type IncorporationApplicant struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:150;not null;index" json:"name"`
	Document  string    `gorm:"size:20;index" json:"document"`
	Phone     string    `gorm:"size:30" json:"phone"`
	Email     string    `gorm:"size:150" json:"email"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (IncorporationApplicant) TableName() string { return "incorporation_applicants" }

// Notary catálogo de notarías.
type Notary struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:120;not null;uniqueIndex" json:"name"`
	City      string    `gorm:"size:80" json:"city"`
	Active    bool      `gorm:"not null;default:true" json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Notary) TableName() string { return "notaries" }

// IncorporationFile expediente. Number es el correlativo del plan (sin huecos ni reutilización). RowVersion sube con cada
// cambio y permite detectar que dos personas tocaron la misma fila (409 en vez de pisarse).
type IncorporationFile struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	PlanID        uint       `gorm:"not null;index;uniqueIndex:idx_inc_file_number,priority:1" json:"plan_id"`
	Number        int        `gorm:"not null;uniqueIndex:idx_inc_file_number,priority:2" json:"number"`
	Kind          string     `gorm:"size:15;not null;default:'constitucion'" json:"kind"`
	BusinessName  string     `gorm:"size:200;not null" json:"business_name"`
	OpenedAt      time.Time  `gorm:"type:date;not null;index" json:"-"`
	ApplicantID   uint       `gorm:"not null;index" json:"applicant_id"`
	CompanyID     *uint      `gorm:"index" json:"company_id,omitempty"`
	ResponsibleID uint       `gorm:"not null;index" json:"responsible_id"`
	SocietyType   string     `gorm:"size:10" json:"society_type"`
	Capital       *float64   `gorm:"type:decimal(15,2)" json:"capital,omitempty"`
	Province      string     `gorm:"size:80" json:"province"`
	NotaryID      *uint      `gorm:"index" json:"notary_id,omitempty"`
	RUC           string     `gorm:"size:11;index" json:"ruc"`
	FinishedAt    *time.Time `gorm:"type:date" json:"-"`
	Status        string     `gorm:"size:12;not null;default:'en_curso';index" json:"status"`
	StatusStage   string     `gorm:"size:40" json:"status_stage"`   // etapa donde se detuvo (abandonado)
	StatusReason  string     `gorm:"size:255" json:"status_reason"` // motivo de abandono / anulación
	StatusAt      *time.Time `json:"status_at,omitempty"`
	Notes         string     `gorm:"type:text" json:"notes"`
	// Texto del objeto social (fase 3): lo usan las plantillas; hasta 1 000 palabras.
	CorporatePurpose string `gorm:"type:text" json:"corporate_purpose"`
	// Dinero (fase 2): costo base del tarifario (los cargos adicionales se suman aparte) y confirmación de los egresos.
	BasePrice           *float64       `gorm:"type:decimal(12,2)" json:"base_price,omitempty"`
	ExpensesConfirmedAt *time.Time     `json:"expenses_confirmed_at,omitempty"`
	RowVersion          int            `gorm:"not null;default:1" json:"row_version"`
	CreatedBy           *uint          `gorm:"index" json:"created_by,omitempty"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
	DeletedAt           gorm.DeletedAt `gorm:"index" json:"-"`
}

func (IncorporationFile) TableName() string { return "incorporation_files" }

// IncorporationFileStage valor actual de una etapa del expediente (una fila por expediente y etapa).
type IncorporationFileStage struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	FileID     uint      `gorm:"not null;uniqueIndex:idx_inc_file_stage,priority:1" json:"file_id"`
	StageDefID uint      `gorm:"not null;uniqueIndex:idx_inc_file_stage,priority:2" json:"stage_def_id"`
	Value      string    `gorm:"size:80" json:"value"`
	UpdatedBy  *uint     `json:"updated_by,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (IncorporationFileStage) TableName() string { return "incorporation_file_stages" }

// IncorporationAudit historial: cada cambio de un campo o etapa es una fila (quién, cuándo, valor anterior y nuevo).
type IncorporationAudit struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	FileID    uint      `gorm:"not null;index" json:"file_id"`
	UserID    *uint     `gorm:"index" json:"user_id,omitempty"`
	Field     string    `gorm:"size:60;not null" json:"field"`
	OldValue  string    `gorm:"size:255" json:"old_value"`
	NewValue  string    `gorm:"size:255" json:"new_value"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

func (IncorporationAudit) TableName() string { return "incorporation_audit" }
