package models

import (
	"time"

	"gorm.io/gorm"
)

// Archivos contables (área Administración): inventario de los libros físicos (actas, diario, mayor…) de las empresas
// clientes del estudio y control de las veces que el cliente se los lleva y los devuelve. Nada se borra de verdad:
// los libros se archivan y las entregas se anulan con motivo.

const (
	BookStatusCustodia  = "custodia"  // en el estudio
	BookStatusEntregado = "entregado" // con el cliente
	BookStatusArchivado = "archivado" // hojas llenas, guardado
	BookStatusObservado = "observado" // perdido, dañado o por revisar
)

// BookType catálogo de tipos de libro. El código (2 a 4 letras o dígitos) abre el código de barras de cada libro y no
// cambia después de creado, porque ya estaría impreso en las etiquetas.
type BookType struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Code        string    `gorm:"size:6;not null;uniqueIndex" json:"code"`
	Name        string    `gorm:"size:120;not null" json:"name"`
	Description string    `gorm:"size:255" json:"description"`
	Active      bool      `gorm:"not null;default:true" json:"active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (BookType) TableName() string { return "book_types" }

// Book ejemplar físico de una empresa. Barcode = TIPO-RUC-NN (NN: correlativo del tipo dentro de la empresa).
type Book struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	CompanyID  uint   `gorm:"not null;index;uniqueIndex:idx_book_seq,priority:1" json:"company_id"`
	BookTypeID uint   `gorm:"not null;index;uniqueIndex:idx_book_seq,priority:2" json:"book_type_id"`
	Sequence   int    `gorm:"not null;uniqueIndex:idx_book_seq,priority:3" json:"sequence"`
	Barcode    string `gorm:"size:40;not null;uniqueIndex" json:"barcode"`
	// Volume: tomo o número del libro («Tomo I», «N° 2»). Period: ejercicio o periodo que cubre («2025»).
	Volume      string         `gorm:"size:60" json:"volume"`
	Period      string         `gorm:"size:30" json:"period"`
	TotalFolios int            `gorm:"not null;default:0" json:"total_folios"`
	LastFolio   int            `gorm:"not null;default:0" json:"last_folio"`
	LegalizedAt *time.Time     `gorm:"type:date" json:"-"`
	Notary      string         `gorm:"size:150" json:"notary"`
	Location    string         `gorm:"size:100" json:"location"`
	Notes       string         `gorm:"type:text" json:"notes"`
	Status      string         `gorm:"size:20;not null;default:'custodia';index" json:"status"`
	StatusNote  string         `gorm:"size:255" json:"status_note"`
	ArchivedAt  *time.Time     `json:"archived_at,omitempty"`
	CreatedBy   *uint          `gorm:"index" json:"created_by,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Book) TableName() string { return "books" }

// BookLoan entrega de uno o varios libros de UNA empresa a quien los retira, con fecha de devolución y firma.
type BookLoan struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	CompanyID      uint       `gorm:"not null;index" json:"company_id"`
	PersonName     string     `gorm:"size:150;not null" json:"person_name"`
	PersonDocument string     `gorm:"size:20" json:"person_document"`
	PersonRelation string     `gorm:"size:30" json:"person_relation"`
	PersonPhone    string     `gorm:"size:30" json:"person_phone"`
	Purpose        string     `gorm:"size:255" json:"purpose"`
	DeliveredAt    time.Time  `gorm:"not null" json:"delivered_at"`
	DueDate        time.Time  `gorm:"type:date;not null;index" json:"-"`
	DeliveredBy    *uint      `gorm:"index" json:"delivered_by,omitempty"`
	SignaturePath  string     `gorm:"size:255" json:"signature_path"`
	Notes          string     `gorm:"type:text" json:"notes"`
	VoidedAt       *time.Time `gorm:"index" json:"voided_at,omitempty"`
	VoidReason     string     `gorm:"size:255" json:"void_reason"`
	VoidedBy       *uint      `json:"voided_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (BookLoan) TableName() string { return "book_loans" }

// BookLoanItem un libro dentro de una entrega; se devuelve por separado (devolución parcial).
type BookLoanItem struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	LoanID      uint       `gorm:"not null;index" json:"loan_id"`
	BookID      uint       `gorm:"not null;index" json:"book_id"`
	FolioOut    int        `gorm:"not null;default:0" json:"folio_out"`
	ReturnedAt  *time.Time `gorm:"index" json:"returned_at,omitempty"`
	FolioIn     *int       `json:"folio_in,omitempty"`
	ReturnedBy  *uint      `json:"returned_by,omitempty"`
	Condition   string     `gorm:"size:20" json:"condition"` // bueno | observado | danado
	ReturnNotes string     `gorm:"size:255" json:"return_notes"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (BookLoanItem) TableName() string { return "book_loan_items" }
