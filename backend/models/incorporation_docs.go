package models

import "time"

// Constitución de empresas, fase 3: socios, checklist, carpeta de adjuntos, plantillas de documentos (Word con variables) y
// seguimiento de SUNARP. Diseño: docs/constitucion-empresas-analisis-y-diseno-2026-12-29.md (secciones 7, 9.6, D22, D23).

// IncorporationPartner socio o partícipe de la sociedad en constitución. Alimenta las plantillas (D22).
type IncorporationPartner struct {
	ID                 uint       `gorm:"primaryKey" json:"id"`
	FileID             uint       `gorm:"not null;index" json:"file_id"`
	Name               string     `gorm:"size:150;not null" json:"name"`
	Document           string     `gorm:"size:20" json:"document"`
	Nationality        string     `gorm:"size:40" json:"nationality"`
	Occupation         string     `gorm:"size:80" json:"occupation"`
	Address            string     `gorm:"size:200" json:"address"`
	CivilStatus        string     `gorm:"size:15" json:"civil_status"`    // soltero, casado, conviviente, divorciado, viudo
	PropertyRegime     string     `gorm:"size:15" json:"property_regime"` // gananciales, separacion (solo casados)
	SpouseName         string     `gorm:"size:150" json:"spouse_name"`
	SpouseDocument     string     `gorm:"size:20" json:"spouse_document"`
	SharePercent       float64    `gorm:"type:decimal(5,2);not null;default:0" json:"share_percent"`
	ContributionKind   string     `gorm:"size:10" json:"contribution_kind"` // dinero | bienes
	ContributionAmount float64    `gorm:"type:decimal(15,2);not null;default:0" json:"contribution_amount"`
	IsManager          bool       `gorm:"not null;default:false" json:"is_manager"`
	Sort               int        `gorm:"not null;default:0" json:"sort"`
	CreatedBy          *uint      `json:"created_by,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	RemovedAt          *time.Time `gorm:"index" json:"removed_at,omitempty"` // se retira, no se borra
}

func (IncorporationPartner) TableName() string { return "incorporation_partners" }

// IncorporationChecklistItem punto del procedimiento de calidad (hoja ESQUEMA). Catálogo editable por clave.
type IncorporationChecklistItem struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	Key         string `gorm:"size:30;not null;uniqueIndex" json:"key"`
	Group       string `gorm:"size:12;not null" json:"group"` // inicio | notaria | registros
	Title       string `gorm:"size:150;not null" json:"title"`
	Description string `gorm:"size:400" json:"description"`
	Sort        int    `gorm:"not null;default:0" json:"sort"`
	Active      bool   `gorm:"not null;default:true" json:"active"`
}

func (IncorporationChecklistItem) TableName() string { return "incorporation_checklist_items" }

// IncorporationFileCheck verificación de un punto del checklist en un expediente (quién y cuándo).
type IncorporationFileCheck struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	FileID    uint      `gorm:"not null;uniqueIndex:idx_inc_file_check,priority:1" json:"file_id"`
	ItemID    uint      `gorm:"not null;uniqueIndex:idx_inc_file_check,priority:2" json:"item_id"`
	CheckedBy uint      `gorm:"not null" json:"checked_by"`
	CheckedAt time.Time `json:"checked_at"`
	Note      string    `gorm:"size:255" json:"note"`
}

func (IncorporationFileCheck) TableName() string { return "incorporation_file_checks" }

// IncorporationAttachment archivo de la carpeta del expediente (DNI, partida, anotación, RUC…). No se borra: se retira con motivo.
type IncorporationAttachment struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	FileID     uint       `gorm:"not null;index" json:"file_id"`
	Kind       string     `gorm:"size:30;not null" json:"kind"`
	Name       string     `gorm:"size:200;not null" json:"name"` // nombre original
	StoredPath string     `gorm:"size:300;not null" json:"-"`    // relativo a STORAGE_PATH; nunca se publica
	Size       int64      `json:"size"`
	UploadedBy uint       `gorm:"not null" json:"uploaded_by"`
	CreatedAt  time.Time  `json:"created_at"`
	VoidedAt   *time.Time `json:"voided_at,omitempty"`
	VoidedBy   *uint      `json:"voided_by,omitempty"`
	VoidReason string     `gorm:"size:255" json:"void_reason"`
}

func (IncorporationAttachment) TableName() string { return "incorporation_attachments" }

// IncorporationTemplate plantilla de un documento para un tipo de sociedad (SocietyType vacío = sirve para todos).
type IncorporationTemplate struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	DocKey      string    `gorm:"size:40;not null;uniqueIndex:idx_inc_template,priority:1" json:"doc_key"`
	SocietyType string    `gorm:"size:10;not null;default:'';uniqueIndex:idx_inc_template,priority:2" json:"society_type"`
	CreatedAt   time.Time `json:"created_at"`
}

func (IncorporationTemplate) TableName() string { return "incorporation_templates" }

// IncorporationTemplateVersion cada archivo Word subido es una versión; la vigente es la de mayor número.
type IncorporationTemplateVersion struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	TemplateID uint      `gorm:"not null;uniqueIndex:idx_inc_tpl_version,priority:1" json:"template_id"`
	Version    int       `gorm:"not null;uniqueIndex:idx_inc_tpl_version,priority:2" json:"version"`
	FileName   string    `gorm:"size:200;not null" json:"file_name"`
	StoredPath string    `gorm:"size:300;not null" json:"-"`
	Size       int64     `json:"size"`
	Variables  []string  `gorm:"serializer:json" json:"variables"` // variables {{…}} que usa el archivo
	Notes      string    `gorm:"size:255" json:"notes"`
	UploadedBy uint      `gorm:"not null" json:"uploaded_by"`
	CreatedAt  time.Time `json:"created_at"`
}

func (IncorporationTemplateVersion) TableName() string { return "incorporation_template_versions" }

// IncorporationGeneratedDoc documento generado para un expediente: qué plantilla y versión se usó y quién lo generó.
type IncorporationGeneratedDoc struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	FileID      uint      `gorm:"not null;index" json:"file_id"`
	DocKey      string    `gorm:"size:40;not null" json:"doc_key"`
	VersionID   uint      `gorm:"not null" json:"version_id"`
	Version     int       `gorm:"not null" json:"version"`
	Name        string    `gorm:"size:200;not null" json:"name"`
	StoredPath  string    `gorm:"size:300;not null" json:"-"`
	Forced      bool      `gorm:"not null;default:false" json:"forced"` // se generó con avisos pendientes
	GeneratedBy uint      `gorm:"not null" json:"generated_by"`
	CreatedAt   time.Time `json:"created_at"`
}

func (IncorporationGeneratedDoc) TableName() string { return "incorporation_generated_docs" }

// IncorporationSunarpQuery cada consulta al estado del título en SUNARP (hoy a mano en SIGUELO): quién, cuándo y qué resultado.
type IncorporationSunarpQuery struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	FileID      uint      `gorm:"not null;index" json:"file_id"`
	TitleNumber string    `gorm:"size:40;not null" json:"title_number"`
	Result      string    `gorm:"size:15;not null" json:"result"` // presentado, observado, liquidado, reingresado, inscrito, sin_cambio
	Note        string    `gorm:"size:255" json:"note"`
	QueriedBy   uint      `gorm:"not null" json:"queried_by"`
	QueriedAt   time.Time `gorm:"index" json:"queried_at"`
}

func (IncorporationSunarpQuery) TableName() string { return "incorporation_sunarp_queries" }
