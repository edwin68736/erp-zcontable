package services

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"miappfiber/config"
	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Archivos contables (área Administración): catálogo de tipos de libro, inventario de libros por empresa (con código
// de barras), entregas a clientes con firma y devoluciones. Los mensajes de error van en español para la persona.

type BookService struct{}

func NewBookService() *BookService { return &BookService{} }

const (
	bookMaxPerPage    = 200
	bookMaxSignature  = 600 * 1024
	bookDateLayout    = "2006-01-02"
	bookSignatureData = "data:image/png;base64,"
)

var (
	bookTypeCodeRe = regexp.MustCompile(`^[A-Z0-9]{2,4}$`)
	pngMagic       = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}

	bookRelations  = map[string]bool{"gerente": true, "contador": true, "representante": true, "mensajero": true, "otro": true}
	bookConditions = map[string]bool{"bueno": true, "observado": true, "danado": true}
)

// DefaultBookTypes tipos de libro con los que arranca el catálogo (editable por el Administrador).
var DefaultBookTypes = []models.BookType{
	{Code: "LA", Name: "Libro de actas", Description: "Actas de junta general de accionistas o socios"},
	{Code: "LD", Name: "Libro diario", Description: "Registro cronológico de las operaciones contables"},
	{Code: "LM", Name: "Libro mayor", Description: "Cuentas contables con sus movimientos"},
	{Code: "IB", Name: "Libro de inventarios y balances", Description: "Inventario valorizado y estados financieros"},
	{Code: "RA", Name: "Registro de acciones", Description: "Titulares de acciones y sus transferencias"},
	{Code: "RC", Name: "Registro de compras", Description: "Comprobantes de compra del periodo"},
	{Code: "RV", Name: "Registro de ventas", Description: "Comprobantes de venta del periodo"},
	{Code: "LC", Name: "Libro de caja y bancos", Description: "Movimientos de caja y cuentas bancarias"},
}

// SeedBookTypes carga el catálogo inicial solo si todavía no hay ningún tipo.
func SeedBookTypes(db *gorm.DB) error {
	var n int64
	if err := db.Model(&models.BookType{}).Count(&n).Error; err != nil || n > 0 {
		return err
	}
	for _, t := range DefaultBookTypes {
		t.Active = true
		if err := db.Create(&t).Error; err != nil {
			return err
		}
	}
	return nil
}

// ─────────────────────────────── Tipos de libro ───────────────────────────────

type BookTypeInput struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Active      *bool  `json:"active"`
}

func (s *BookService) ListTypes(onlyActive bool) ([]models.BookType, error) {
	var rows []models.BookType
	q := database.DB.Order("name ASC")
	if onlyActive {
		q = q.Where("active = ?", true)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []models.BookType{}
	}
	return rows, nil
}

func cleanText(v string, max int, label string) (string, error) {
	v = strings.Join(strings.Fields(v), " ")
	if utf8.RuneCountInString(v) > max {
		return "", fmt.Errorf("%s es demasiado largo (máximo %d caracteres)", label, max)
	}
	return v, nil
}

// requiredText como cleanText pero exige que no quede vacío.
func requiredText(v string, max int, label, missing string) (string, error) {
	v, err := cleanText(v, max, label)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", errors.New(missing)
	}
	return v, nil
}

func (s *BookService) CreateType(in BookTypeInput) (*models.BookType, error) {
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if !bookTypeCodeRe.MatchString(code) {
		return nil, errors.New("el código debe tener de 2 a 4 letras o números (sin espacios ni guiones)")
	}
	name, err := requiredText(in.Name, 120, "el nombre", "escriba el nombre del libro")
	if err != nil {
		return nil, err
	}
	desc, err := cleanText(in.Description, 255, "la descripción")
	if err != nil {
		return nil, err
	}
	var n int64
	if err := database.DB.Model(&models.BookType{}).Where("code = ?", code).Count(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, fmt.Errorf("ya existe un tipo de libro con el código %s", code)
	}
	t := &models.BookType{Code: code, Name: name, Description: desc, Active: true}
	if err := database.DB.Create(t).Error; err != nil {
		return nil, err
	}
	return t, nil
}

// UpdateType edita nombre, descripción y estado. El código no cambia: ya está impreso en las etiquetas.
func (s *BookService) UpdateType(id uint, in BookTypeInput) (*models.BookType, error) {
	var t models.BookType
	if err := database.DB.First(&t, id).Error; err != nil {
		return nil, errors.New("tipo de libro no encontrado")
	}
	name, err := requiredText(in.Name, 120, "el nombre", "escriba el nombre del libro")
	if err != nil {
		return nil, err
	}
	desc, err := cleanText(in.Description, 255, "la descripción")
	if err != nil {
		return nil, err
	}
	t.Name, t.Description = name, desc
	if in.Active != nil {
		t.Active = *in.Active
	}
	if err := database.DB.Save(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

// ─────────────────────────────── Empresas ───────────────────────────────

type BookCompanyDTO struct {
	ID           uint   `json:"id"`
	RUC          string `json:"ruc"`
	BusinessName string `json:"business_name"`
	Code         string `json:"code"`
}

// Companies empresas del estudio donde se pueden registrar libros y hacer entregas (activas y visibles).
func (s *BookService) Companies() ([]BookCompanyDTO, error) {
	var cs []models.Company
	q := database.DB.Model(&models.Company{}).Select("id, internal_code, ruc, business_name")
	q = scopeVisibleCompanies(q, "companies").Order("business_name ASC")
	if err := q.Find(&cs).Error; err != nil {
		return nil, err
	}
	out := make([]BookCompanyDTO, 0, len(cs))
	for _, c := range cs {
		out = append(out, BookCompanyDTO{ID: c.ID, RUC: strings.TrimSpace(c.RUC), BusinessName: strings.TrimSpace(c.BusinessName), Code: strings.TrimSpace(c.InternalCode)})
	}
	return out, nil
}

// ─────────────────────────────── Libros ───────────────────────────────

type BookHolderDTO struct {
	LoanID     uint   `json:"loan_id"`
	LoanCode   string `json:"loan_code"`
	PersonName string `json:"person_name"`
	DueDate    string `json:"due_date"`
	Overdue    bool   `json:"overdue"`
}

type BookDTO struct {
	ID          uint           `json:"id"`
	CompanyID   uint           `json:"company_id"`
	CompanyName string         `json:"company_name"`
	CompanyRUC  string         `json:"company_ruc"`
	TypeID      uint           `json:"book_type_id"`
	TypeCode    string         `json:"type_code"`
	TypeName    string         `json:"type_name"`
	Sequence    int            `json:"sequence"`
	Barcode     string         `json:"barcode"`
	Volume      string         `json:"volume"`
	Period      string         `json:"period"`
	TotalFolios int            `json:"total_folios"`
	LastFolio   int            `json:"last_folio"`
	LegalizedAt string         `json:"legalized_at"`
	Notary      string         `json:"notary"`
	Location    string         `json:"location"`
	Notes       string         `json:"notes"`
	Status      string         `json:"status"`
	StatusNote  string         `json:"status_note"`
	ArchivedAt  string         `json:"archived_at"`
	Holder      *BookHolderDTO `json:"holder,omitempty"`
	History     []LoanItemDTO  `json:"history,omitempty"`
}

type BookInput struct {
	CompanyID   uint   `json:"company_id"`
	BookTypeID  uint   `json:"book_type_id"`
	Volume      string `json:"volume"`
	Period      string `json:"period"`
	TotalFolios int    `json:"total_folios"`
	LastFolio   int    `json:"last_folio"`
	LegalizedAt string `json:"legalized_at"`
	Notary      string `json:"notary"`
	Location    string `json:"location"`
	Notes       string `json:"notes"`
}

func fmtDate(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format(bookDateLayout)
}

// BookBarcode TIPO-RUC-NN: tipo + RUC + correlativo de ese tipo dentro de la empresa (mínimo 2 dígitos).
func BookBarcode(typeCode, ruc string, seq int) string {
	return fmt.Sprintf("%s-%s-%02d", typeCode, ruc, seq)
}

func normalizeBookCode(raw string) string { return strings.ToUpper(strings.TrimSpace(raw)) }

type bookValues struct {
	volume, period, notary, location, notes string
	total, last                             int
	legalized                               *time.Time
}

func parseBookValues(in BookInput) (*bookValues, error) {
	var v bookValues
	var err error
	if v.volume, err = cleanText(in.Volume, 60, "el tomo o número"); err != nil {
		return nil, err
	}
	if v.period, err = cleanText(in.Period, 30, "el periodo"); err != nil {
		return nil, err
	}
	if v.notary, err = cleanText(in.Notary, 150, "la notaría"); err != nil {
		return nil, err
	}
	if v.location, err = cleanText(in.Location, 100, "la ubicación"); err != nil {
		return nil, err
	}
	v.notes = strings.TrimSpace(in.Notes)
	if utf8.RuneCountInString(v.notes) > 2000 {
		return nil, errors.New("las observaciones son demasiado largas (máximo 2000 caracteres)")
	}
	if in.TotalFolios < 0 || in.TotalFolios > 100000 {
		return nil, errors.New("el total de folios no es válido")
	}
	if in.LastFolio < 0 || (in.TotalFolios > 0 && in.LastFolio > in.TotalFolios) {
		return nil, errors.New("el último folio usado no puede pasar del total de folios")
	}
	v.total, v.last = in.TotalFolios, in.LastFolio
	if d := strings.TrimSpace(in.LegalizedAt); d != "" {
		t, err := time.ParseInLocation(bookDateLayout, d, time.Local)
		if err != nil {
			return nil, errors.New("la fecha de legalización no es válida")
		}
		v.legalized = &t
	}
	return &v, nil
}

func isDuplicateKeyError(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "duplicate") || strings.Contains(m, "unique constraint")
}

func (s *BookService) CreateBook(in BookInput, userID uint) (*BookDTO, error) {
	v, err := parseBookValues(in)
	if err != nil {
		return nil, err
	}
	var company models.Company
	cq := scopeVisibleCompanies(database.DB.Model(&models.Company{}), "companies")
	if err := cq.First(&company, in.CompanyID).Error; err != nil {
		return nil, errors.New("seleccione una empresa activa del estudio")
	}
	var bt models.BookType
	if err := database.DB.First(&bt, in.BookTypeID).Error; err != nil || !bt.Active {
		return nil, errors.New("seleccione un tipo de libro activo")
	}
	ruc := strings.TrimSpace(company.RUC)

	var book models.Book
	// El correlativo se calcula incluyendo libros ya eliminados para que un código nunca se reutilice. Si dos personas
	// registran a la vez, el índice único del código obliga a reintentar con el siguiente número.
	for attempt := 0; attempt < 4; attempt++ {
		var maxSeq int
		if err = database.DB.Unscoped().Model(&models.Book{}).
			Where("company_id = ? AND book_type_id = ?", company.ID, bt.ID).
			Select("COALESCE(MAX(sequence), 0)").Scan(&maxSeq).Error; err != nil {
			return nil, err
		}
		seq := maxSeq + 1
		book = models.Book{
			CompanyID: company.ID, BookTypeID: bt.ID, Sequence: seq, Barcode: BookBarcode(bt.Code, ruc, seq),
			Volume: v.volume, Period: v.period, TotalFolios: v.total, LastFolio: v.last, LegalizedAt: v.legalized,
			Notary: v.notary, Location: v.location, Notes: v.notes, Status: models.BookStatusCustodia,
		}
		if userID > 0 {
			book.CreatedBy = &userID
		}
		err = database.DB.Create(&book).Error
		if err == nil {
			break
		}
		if !isDuplicateKeyError(err) {
			return nil, err
		}
	}
	if err != nil {
		return nil, errors.New("no se pudo asignar el código del libro, intente de nuevo")
	}
	return s.GetBook(book.ID)
}

// UpdateBook edita los datos del libro (no su empresa, tipo ni código, que ya están impresos).
func (s *BookService) UpdateBook(id uint, in BookInput) (*BookDTO, error) {
	var b models.Book
	if err := database.DB.First(&b, id).Error; err != nil {
		return nil, errors.New("libro no encontrado")
	}
	v, err := parseBookValues(in)
	if err != nil {
		return nil, err
	}
	b.Volume, b.Period, b.TotalFolios, b.LastFolio = v.volume, v.period, v.total, v.last
	b.LegalizedAt, b.Notary, b.Location, b.Notes = v.legalized, v.notary, v.location, v.notes
	if err := database.DB.Save(&b).Error; err != nil {
		return nil, err
	}
	return s.GetBook(id)
}

// SetBookStatus cambia el estado de un libro que está en el estudio: archive, unarchive, observe o unobserve.
// Un libro entregado no se archiva ni se marca: primero se devuelve.
func (s *BookService) SetBookStatus(id uint, action, note string) (*BookDTO, error) {
	var b models.Book
	if err := database.DB.First(&b, id).Error; err != nil {
		return nil, errors.New("libro no encontrado")
	}
	if b.Status == models.BookStatusEntregado {
		return nil, errors.New("el libro está entregado a un cliente: registre primero su devolución")
	}
	note, err := cleanText(note, 255, "el motivo")
	if err != nil {
		return nil, err
	}
	now := time.Now()
	switch action {
	case "archive":
		if b.Status == models.BookStatusArchivado {
			return nil, errors.New("el libro ya está archivado")
		}
		b.Status, b.ArchivedAt, b.StatusNote = models.BookStatusArchivado, &now, note
	case "unarchive":
		if b.Status != models.BookStatusArchivado {
			return nil, errors.New("el libro no está archivado")
		}
		if note == "" {
			return nil, errors.New("indique el motivo para sacar el libro del archivo")
		}
		b.Status, b.ArchivedAt, b.StatusNote = models.BookStatusCustodia, nil, note
	case "observe":
		if b.Status == models.BookStatusArchivado {
			return nil, errors.New("saque primero el libro del archivo")
		}
		if note == "" {
			return nil, errors.New("indique el motivo (perdido, dañado, por revisar…)")
		}
		b.Status, b.StatusNote = models.BookStatusObservado, note
	case "unobserve":
		if b.Status != models.BookStatusObservado {
			return nil, errors.New("el libro no está observado")
		}
		b.Status, b.StatusNote = models.BookStatusCustodia, note
	default:
		return nil, errors.New("acción no válida")
	}
	if err := database.DB.Save(&b).Error; err != nil {
		return nil, err
	}
	return s.GetBook(id)
}

type bookRow struct {
	ID          uint
	CompanyID   uint
	CompanyName string
	CompanyRUC  string
	TypeID      uint
	TypeCode    string
	TypeName    string
	Sequence    int
	Barcode     string
	Volume      string
	Period      string
	TotalFolios int
	LastFolio   int
	LegalizedAt *time.Time
	Notary      string
	Location    string
	Notes       string
	Status      string
	StatusNote  string
	ArchivedAt  *time.Time
}

const bookSelect = `b.id, b.company_id, co.business_name AS company_name, co.ruc AS company_ruc, b.book_type_id AS type_id,
	t.code AS type_code, t.name AS type_name, b.sequence, b.barcode, b.volume, b.period, b.total_folios, b.last_folio,
	b.legalized_at, b.notary, b.location, b.notes, b.status, b.status_note, b.archived_at`

func bookBaseQuery() *gorm.DB {
	return database.DB.Table("books b").
		Joins("JOIN companies co ON co.id = b.company_id AND co.deleted_at IS NULL").
		Joins("JOIN book_types t ON t.id = b.book_type_id").
		Where("b.deleted_at IS NULL")
}

func (r bookRow) dto() BookDTO {
	return BookDTO{
		ID: r.ID, CompanyID: r.CompanyID, CompanyName: strings.TrimSpace(r.CompanyName), CompanyRUC: strings.TrimSpace(r.CompanyRUC),
		TypeID: r.TypeID, TypeCode: r.TypeCode, TypeName: r.TypeName, Sequence: r.Sequence, Barcode: r.Barcode,
		Volume: r.Volume, Period: r.Period, TotalFolios: r.TotalFolios, LastFolio: r.LastFolio,
		LegalizedAt: fmtDate(r.LegalizedAt), Notary: r.Notary, Location: r.Location, Notes: r.Notes,
		Status: r.Status, StatusNote: r.StatusNote, ArchivedAt: fmtDate(r.ArchivedAt),
	}
}

func loanCode(id uint) string { return fmt.Sprintf("EL-%06d", id) }

// attachHolders completa, para los libros entregados, quién los tiene y para cuándo debían volver.
func attachHolders(dtos []BookDTO, today string) error {
	var ids []uint
	for _, d := range dtos {
		if d.Status == models.BookStatusEntregado {
			ids = append(ids, d.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var rows []struct {
		BookID     uint
		LoanID     uint
		PersonName string
		DueDate    time.Time
	}
	err := database.DB.Table("book_loan_items i").
		Select("i.book_id, l.id AS loan_id, l.person_name, l.due_date").
		Joins("JOIN book_loans l ON l.id = i.loan_id").
		Where("i.book_id IN ? AND i.returned_at IS NULL AND l.voided_at IS NULL", ids).Scan(&rows).Error
	if err != nil {
		return err
	}
	byBook := map[uint]*BookHolderDTO{}
	for _, r := range rows {
		due := r.DueDate.In(time.Local).Format(bookDateLayout)
		byBook[r.BookID] = &BookHolderDTO{LoanID: r.LoanID, LoanCode: loanCode(r.LoanID), PersonName: r.PersonName, DueDate: due, Overdue: due < today}
	}
	for i := range dtos {
		dtos[i].Holder = byBook[dtos[i].ID]
	}
	return nil
}

type BookListParams struct {
	Q         string
	CompanyID uint
	TypeID    uint
	Status    string // custodia | entregado | archivado | observado | overdue | "" (todos)
	Today     string // AAAA-MM-DD de Lima
	Page      int
	PerPage   int
}

type BookCounts struct {
	All       int `json:"all"`
	Custodia  int `json:"custodia"`
	Entregado int `json:"entregado"`
	Archivado int `json:"archivado"`
	Observado int `json:"observado"`
	Overdue   int `json:"overdue"`
}

type BookListResult struct {
	Rows       []BookDTO
	Total      int
	Page       int
	PerPage    int
	TotalPages int
	Counts     BookCounts
}

func todayOrLima(raw string) string {
	if t, err := time.Parse(bookDateLayout, strings.TrimSpace(raw)); err == nil {
		return t.Format(bookDateLayout)
	}
	return time.Now().UTC().Add(-5 * time.Hour).Format(bookDateLayout) // Lima = UTC-5
}

func overdueExists(today string) (string, string) {
	return `EXISTS (SELECT 1 FROM book_loan_items i JOIN book_loans l ON l.id = i.loan_id
		WHERE i.book_id = b.id AND i.returned_at IS NULL AND l.voided_at IS NULL AND l.due_date < ?)`, today
}

func clampPage(page, perPage, total int) (int, int, int) {
	if perPage <= 0 {
		perPage = 20
	}
	if perPage > bookMaxPerPage {
		perPage = bookMaxPerPage
	}
	pages := (total + perPage - 1) / perPage
	if page < 1 {
		page = 1
	}
	if pages > 0 && page > pages {
		page = pages
	}
	return page, perPage, pages
}

func (s *BookService) ListBooks(p BookListParams) (*BookListResult, error) {
	today := todayOrLima(p.Today)
	q := bookBaseQuery()
	if needle := strings.TrimSpace(p.Q); needle != "" {
		like := "%" + strings.ToLower(needle) + "%"
		q = q.Where(`(LOWER(b.barcode) LIKE ? OR LOWER(co.business_name) LIKE ? OR co.ruc LIKE ? OR LOWER(b.volume) LIKE ?
			OR LOWER(b.period) LIKE ? OR LOWER(t.name) LIKE ?)`, like, like, "%"+needle+"%", like, like, like)
	}
	if p.CompanyID > 0 {
		q = q.Where("b.company_id = ?", p.CompanyID)
	}
	if p.TypeID > 0 {
		q = q.Where("b.book_type_id = ?", p.TypeID)
	}
	switch p.Status {
	case models.BookStatusCustodia, models.BookStatusEntregado, models.BookStatusArchivado, models.BookStatusObservado:
		q = q.Where("b.status = ?", p.Status)
	case "overdue":
		cond, arg := overdueExists(today)
		q = q.Where("b.status = ?", models.BookStatusEntregado).Where(cond, arg)
	}

	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, err
	}
	page, perPage, pages := clampPage(p.Page, p.PerPage, int(total))

	var rows []bookRow
	err := q.Select(bookSelect).Order("co.business_name ASC, t.name ASC, b.sequence ASC").
		Offset((page - 1) * perPage).Limit(perPage).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	dtos := make([]BookDTO, 0, len(rows))
	for _, r := range rows {
		dtos = append(dtos, r.dto())
	}
	if err := attachHolders(dtos, today); err != nil {
		return nil, err
	}

	counts, err := s.bookCounts(today)
	if err != nil {
		return nil, err
	}
	return &BookListResult{Rows: dtos, Total: int(total), Page: page, PerPage: perPage, TotalPages: pages, Counts: counts}, nil
}

// bookCounts totales de las insignias (sobre todos los libros, sin los filtros de la pantalla).
func (s *BookService) bookCounts(today string) (BookCounts, error) {
	var c BookCounts
	var byStatus []struct {
		Status string
		N      int
	}
	if err := bookBaseQuery().Select("b.status AS status, COUNT(*) AS n").Group("b.status").Scan(&byStatus).Error; err != nil {
		return c, err
	}
	for _, r := range byStatus {
		c.All += r.N
		switch r.Status {
		case models.BookStatusCustodia:
			c.Custodia = r.N
		case models.BookStatusEntregado:
			c.Entregado = r.N
		case models.BookStatusArchivado:
			c.Archivado = r.N
		case models.BookStatusObservado:
			c.Observado = r.N
		}
	}
	cond, arg := overdueExists(today)
	var n int64
	if err := bookBaseQuery().Where("b.status = ?", models.BookStatusEntregado).Where(cond, arg).Count(&n).Error; err != nil {
		return c, err
	}
	c.Overdue = int(n)
	return c, nil
}

// BooksInCustody libros de una empresa que están en el estudio (los que se pueden entregar).
func (s *BookService) BooksInCustody(companyID uint) ([]BookDTO, error) {
	var rows []bookRow
	err := bookBaseQuery().Select(bookSelect).
		Where("b.company_id = ? AND b.status = ?", companyID, models.BookStatusCustodia).
		Order("t.name ASC, b.sequence ASC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]BookDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

func (s *BookService) GetBook(id uint) (*BookDTO, error) {
	var r bookRow
	res := bookBaseQuery().Select(bookSelect).Where("b.id = ?", id).Limit(1).Scan(&r)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, errors.New("libro no encontrado")
	}
	list := []BookDTO{r.dto()}
	if err := attachHolders(list, todayOrLima("")); err != nil {
		return nil, err
	}
	d := list[0]
	hist, err := s.bookHistory(id)
	if err != nil {
		return nil, err
	}
	d.History = hist
	return &d, nil
}

// GetBookByCode busca un libro por el contenido de su código de barras (lo que lee el lector o la cámara).
func (s *BookService) GetBookByCode(code string) (*BookDTO, error) {
	code = normalizeBookCode(code)
	if code == "" {
		return nil, errors.New("código vacío")
	}
	var id uint
	res := database.DB.Model(&models.Book{}).Where("barcode = ?", code).Select("id").Limit(1).Scan(&id)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 || id == 0 {
		return nil, errors.New("no hay ningún libro con el código " + code)
	}
	return s.GetBook(id)
}

// ─────────────────────────────── Entregas ───────────────────────────────

type LoanItemDTO struct {
	ID             uint   `json:"id"`
	LoanID         uint   `json:"loan_id"`
	LoanCode       string `json:"loan_code,omitempty"`
	PersonName     string `json:"person_name,omitempty"`
	DeliveredAt    string `json:"delivered_at,omitempty"`
	BookID         uint   `json:"book_id"`
	Barcode        string `json:"barcode"`
	TypeName       string `json:"type_name"`
	Volume         string `json:"volume"`
	Period         string `json:"period"`
	TotalFolios    int    `json:"total_folios"`
	FolioOut       int    `json:"folio_out"`
	ReturnedAt     string `json:"returned_at"`
	FolioIn        *int   `json:"folio_in"`
	Condition      string `json:"condition"`
	ReturnNotes    string `json:"return_notes"`
	ReturnedByName string `json:"returned_by_name"`
}

type loanItemRow struct {
	ID             uint
	LoanID         uint
	PersonName     string
	DeliveredAt    time.Time
	BookID         uint
	Barcode        string
	TypeName       string
	Volume         string
	Period         string
	TotalFolios    int
	FolioOut       int
	ReturnedAt     *time.Time
	FolioIn        *int
	Condition      string
	ReturnNotes    string
	ReturnedByName string
}

const loanItemSelect = `i.id, i.loan_id, l.person_name, l.delivered_at, i.book_id, b.barcode, t.name AS type_name, b.volume, b.period,
	b.total_folios, i.folio_out, i.returned_at, i.folio_in, i.condition, i.return_notes, u.name AS returned_by_name`

func loanItemQuery() *gorm.DB {
	return database.DB.Table("book_loan_items i").
		Joins("JOIN book_loans l ON l.id = i.loan_id").
		Joins("JOIN books b ON b.id = i.book_id").
		Joins("JOIN book_types t ON t.id = b.book_type_id").
		Joins("LEFT JOIN users u ON u.id = i.returned_by")
}

func (r loanItemRow) dto() LoanItemDTO {
	d := LoanItemDTO{
		ID: r.ID, LoanID: r.LoanID, LoanCode: loanCode(r.LoanID), PersonName: r.PersonName,
		DeliveredAt: r.DeliveredAt.In(time.Local).Format(time.RFC3339), BookID: r.BookID, Barcode: r.Barcode,
		TypeName: r.TypeName, Volume: r.Volume, Period: r.Period, TotalFolios: r.TotalFolios, FolioOut: r.FolioOut,
		FolioIn: r.FolioIn, Condition: r.Condition, ReturnNotes: r.ReturnNotes, ReturnedByName: r.ReturnedByName,
	}
	if r.ReturnedAt != nil {
		d.ReturnedAt = r.ReturnedAt.In(time.Local).Format(time.RFC3339)
	}
	return d
}

func (s *BookService) bookHistory(bookID uint) ([]LoanItemDTO, error) {
	var rows []loanItemRow
	err := loanItemQuery().Select(loanItemSelect).
		Where("i.book_id = ? AND l.voided_at IS NULL", bookID).Order("l.delivered_at DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]LoanItemDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto())
	}
	return out, nil
}

type LoanDTO struct {
	ID              uint          `json:"id"`
	Code            string        `json:"code"`
	CompanyID       uint          `json:"company_id"`
	CompanyName     string        `json:"company_name"`
	CompanyRUC      string        `json:"company_ruc"`
	PersonName      string        `json:"person_name"`
	PersonDocument  string        `json:"person_document"`
	PersonRelation  string        `json:"person_relation"`
	PersonPhone     string        `json:"person_phone"`
	Purpose         string        `json:"purpose"`
	DeliveredAt     string        `json:"delivered_at"`
	DueDate         string        `json:"due_date"`
	DeliveredByName string        `json:"delivered_by_name"`
	SignatureURL    string        `json:"signature_url"`
	Notes           string        `json:"notes"`
	Voided          bool          `json:"voided"`
	VoidReason      string        `json:"void_reason"`
	ItemsTotal      int           `json:"items_total"`
	ItemsPending    int           `json:"items_pending"`
	Overdue         bool          `json:"overdue"`
	Items           []LoanItemDTO `json:"items,omitempty"`
}

type loanRow struct {
	ID              uint
	CompanyID       uint
	CompanyName     string
	CompanyRUC      string
	PersonName      string
	PersonDocument  string
	PersonRelation  string
	PersonPhone     string
	Purpose         string
	DeliveredAt     time.Time
	DueDate         time.Time
	DeliveredByName string
	SignaturePath   string
	Notes           string
	VoidedAt        *time.Time
	VoidReason      string
	ItemsTotal      int
	ItemsPending    int
}

const loanSelect = `l.id, l.company_id, co.business_name AS company_name, co.ruc AS company_ruc, l.person_name, l.person_document,
	l.person_relation, l.person_phone, l.purpose, l.delivered_at, l.due_date, u.name AS delivered_by_name, l.signature_path,
	l.notes, l.voided_at, l.void_reason, COALESCE(a.total, 0) AS items_total, COALESCE(a.pending, 0) AS items_pending`

func loanBaseQuery() *gorm.DB {
	return database.DB.Table("book_loans l").
		Joins("JOIN companies co ON co.id = l.company_id AND co.deleted_at IS NULL").
		Joins("LEFT JOIN users u ON u.id = l.delivered_by").
		Joins(`LEFT JOIN (SELECT loan_id, COUNT(*) AS total, SUM(CASE WHEN returned_at IS NULL THEN 1 ELSE 0 END) AS pending
			FROM book_loan_items GROUP BY loan_id) a ON a.loan_id = l.id`)
}

func (r loanRow) dto(today string) LoanDTO {
	due := r.DueDate.In(time.Local).Format(bookDateLayout)
	d := LoanDTO{
		ID: r.ID, Code: loanCode(r.ID), CompanyID: r.CompanyID, CompanyName: strings.TrimSpace(r.CompanyName), CompanyRUC: strings.TrimSpace(r.CompanyRUC),
		PersonName: r.PersonName, PersonDocument: r.PersonDocument, PersonRelation: r.PersonRelation, PersonPhone: r.PersonPhone,
		Purpose: r.Purpose, DeliveredAt: r.DeliveredAt.In(time.Local).Format(time.RFC3339), DueDate: due,
		DeliveredByName: r.DeliveredByName, SignatureURL: r.SignaturePath, Notes: r.Notes, Voided: r.VoidedAt != nil,
		VoidReason: r.VoidReason, ItemsTotal: r.ItemsTotal, ItemsPending: r.ItemsPending,
	}
	d.Overdue = !d.Voided && d.ItemsPending > 0 && due < today
	return d
}

type LoanListParams struct {
	Q         string
	CompanyID uint
	Status    string // pending | overdue | closed | voided | "" (todas)
	Today     string
	Page      int
	PerPage   int
}

type LoanCounts struct {
	Pending int `json:"pending"`
	Overdue int `json:"overdue"`
	Closed  int `json:"closed"`
	Voided  int `json:"voided"`
}

type LoanListResult struct {
	Rows       []LoanDTO
	Total      int
	Page       int
	PerPage    int
	TotalPages int
	Counts     LoanCounts
}

func applyLoanStatus(q *gorm.DB, status, today string) *gorm.DB {
	switch status {
	case "pending":
		return q.Where("l.voided_at IS NULL AND COALESCE(a.pending, 0) > 0")
	case "overdue":
		return q.Where("l.voided_at IS NULL AND COALESCE(a.pending, 0) > 0 AND l.due_date < ?", today)
	case "closed":
		return q.Where("l.voided_at IS NULL AND COALESCE(a.pending, 0) = 0")
	case "voided":
		return q.Where("l.voided_at IS NOT NULL")
	}
	return q
}

func (s *BookService) ListLoans(p LoanListParams) (*LoanListResult, error) {
	today := todayOrLima(p.Today)
	q := loanBaseQuery()
	if needle := strings.TrimSpace(p.Q); needle != "" {
		like := "%" + strings.ToLower(needle) + "%"
		q = q.Where("(LOWER(co.business_name) LIKE ? OR co.ruc LIKE ? OR LOWER(l.person_name) LIKE ? OR l.person_document LIKE ?)", like, "%"+needle+"%", like, "%"+needle+"%")
	}
	if p.CompanyID > 0 {
		q = q.Where("l.company_id = ?", p.CompanyID)
	}
	q = applyLoanStatus(q, p.Status, today)

	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, err
	}
	page, perPage, pages := clampPage(p.Page, p.PerPage, int(total))
	var rows []loanRow
	if err := q.Select(loanSelect).Order("l.delivered_at DESC, l.id DESC").Offset((page - 1) * perPage).Limit(perPage).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]LoanDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.dto(today))
	}

	var counts LoanCounts
	for key, dst := range map[string]*int{"pending": &counts.Pending, "overdue": &counts.Overdue, "closed": &counts.Closed, "voided": &counts.Voided} {
		var n int64
		if err := applyLoanStatus(loanBaseQuery(), key, today).Count(&n).Error; err != nil {
			return nil, err
		}
		*dst = int(n)
	}
	return &LoanListResult{Rows: out, Total: int(total), Page: page, PerPage: perPage, TotalPages: pages, Counts: counts}, nil
}

func (s *BookService) GetLoan(id uint) (*LoanDTO, error) {
	var r loanRow
	res := loanBaseQuery().Select(loanSelect).Where("l.id = ?", id).Limit(1).Scan(&r)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, errors.New("entrega no encontrada")
	}
	d := r.dto(todayOrLima(""))
	var items []loanItemRow
	if err := loanItemQuery().Select(loanItemSelect).Where("i.loan_id = ?", id).Order("i.id ASC").Scan(&items).Error; err != nil {
		return nil, err
	}
	for _, it := range items {
		d.Items = append(d.Items, it.dto())
	}
	return &d, nil
}

type LoanInput struct {
	CompanyID      uint   `json:"company_id"`
	BookIDs        []uint `json:"book_ids"`
	PersonName     string `json:"person_name"`
	PersonDocument string `json:"person_document"`
	PersonRelation string `json:"person_relation"`
	PersonPhone    string `json:"person_phone"`
	Purpose        string `json:"purpose"`
	DueDate        string `json:"due_date"`
	Notes          string `json:"notes"`
	// Signature: imagen PNG de la firma como data URL (data:image/png;base64,…), tomada en pantalla.
	Signature string `json:"signature"`
}

// decodeSignature valida la firma recibida: debe ser un PNG razonablemente pequeño.
func decodeSignature(dataURL string) ([]byte, error) {
	dataURL = strings.TrimSpace(dataURL)
	if !strings.HasPrefix(dataURL, bookSignatureData) {
		return nil, errors.New("falta la firma de quien retira los libros")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, bookSignatureData))
	if err != nil || len(raw) < len(pngMagic) || string(raw[:len(pngMagic)]) != string(pngMagic) {
		return nil, errors.New("la firma no es una imagen válida")
	}
	if len(raw) > bookMaxSignature {
		return nil, errors.New("la firma es demasiado pesada, vuelva a firmar")
	}
	return raw, nil
}

func saveBookSignature(png []byte) (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	name := "firma_" + hex.EncodeToString(buf) + ".png"
	dir := filepath.Join(config.AppConfig.StoragePath, "books", "signatures")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, name), png, 0o644); err != nil {
		return "", err
	}
	return "/storage/books/signatures/" + name, nil
}

// CreateLoan registra la entrega de libros en custodia de UNA empresa. Exige quién retira, la fecha de devolución
// (no anterior a hoy) y la firma tomada en pantalla.
func (s *BookService) CreateLoan(in LoanInput, userID uint) (*LoanDTO, error) {
	name, err := requiredText(in.PersonName, 150, "el nombre", "escriba el nombre de quien retira los libros")
	if err != nil {
		return nil, err
	}
	doc, err := cleanText(in.PersonDocument, 20, "el documento")
	if err != nil {
		return nil, err
	}
	phone, err := cleanText(in.PersonPhone, 30, "el teléfono")
	if err != nil {
		return nil, err
	}
	purpose, err := cleanText(in.Purpose, 255, "el motivo")
	if err != nil {
		return nil, err
	}
	relation := strings.ToLower(strings.TrimSpace(in.PersonRelation))
	if relation == "" {
		relation = "otro"
	}
	if !bookRelations[relation] {
		return nil, errors.New("la relación con la empresa no es válida")
	}
	notes := strings.TrimSpace(in.Notes)
	if utf8.RuneCountInString(notes) > 2000 {
		return nil, errors.New("las observaciones son demasiado largas")
	}
	due, err := time.ParseInLocation(bookDateLayout, strings.TrimSpace(in.DueDate), time.Local)
	if err != nil {
		return nil, errors.New("indique la fecha de devolución")
	}
	if due.Format(bookDateLayout) < todayOrLima("") {
		return nil, errors.New("la fecha de devolución no puede ser anterior a hoy")
	}
	ids := uniqueIDs(in.BookIDs)
	if len(ids) == 0 {
		return nil, errors.New("seleccione al menos un libro")
	}
	png, err := decodeSignature(in.Signature)
	if err != nil {
		return nil, err
	}

	var books []models.Book
	if err := database.DB.Where("id IN ?", ids).Find(&books).Error; err != nil {
		return nil, err
	}
	if len(books) != len(ids) {
		return nil, errors.New("algún libro seleccionado no existe")
	}
	for _, b := range books {
		if b.CompanyID != in.CompanyID {
			return nil, errors.New("todos los libros de una entrega deben ser de la misma empresa")
		}
		if b.Status != models.BookStatusCustodia {
			return nil, fmt.Errorf("el libro %s no está en el estudio (estado: %s)", b.Barcode, b.Status)
		}
	}
	sigURL, err := saveBookSignature(png)
	if err != nil {
		return nil, errors.New("no se pudo guardar la firma")
	}

	loan := models.BookLoan{
		CompanyID: in.CompanyID, PersonName: name, PersonDocument: doc, PersonRelation: relation, PersonPhone: phone,
		Purpose: purpose, DeliveredAt: time.Now(), DueDate: due, SignaturePath: sigURL, Notes: notes,
	}
	if userID > 0 {
		loan.DeliveredBy = &userID
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&loan).Error; err != nil {
			return err
		}
		for _, b := range books {
			// Pasar a «entregado» solo si sigue en custodia: dos personas no pueden entregar el mismo libro a la vez.
			res := tx.Model(&models.Book{}).Where("id = ? AND status = ?", b.ID, models.BookStatusCustodia).Update("status", models.BookStatusEntregado)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return fmt.Errorf("el libro %s acaba de ser entregado por otra persona", b.Barcode)
			}
			if err := tx.Create(&models.BookLoanItem{LoanID: loan.ID, BookID: b.ID, FolioOut: b.LastFolio}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		_ = os.Remove(filepath.Join(config.AppConfig.StoragePath, strings.TrimPrefix(sigURL, "/storage/")))
		return nil, err
	}
	return s.GetLoan(loan.ID)
}

func uniqueIDs(in []uint) []uint {
	seen := map[uint]bool{}
	var out []uint
	for _, id := range in {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

type ReturnItemInput struct {
	ItemID    uint   `json:"item_id"`
	FolioIn   int    `json:"folio_in"`
	Condition string `json:"condition"` // bueno | observado | danado
	Notes     string `json:"notes"`
}

type ReturnResult struct {
	Loan *LoanDTO `json:"loan"`
	// SuggestArchive códigos de los libros que volvieron con todos sus folios usados (conviene archivarlos).
	SuggestArchive []string `json:"suggest_archive"`
}

// ReturnItems registra la devolución de uno o varios libros de una entrega (la devolución puede ser parcial). Guarda el
// último folio con el que volvió cada libro. Un libro devuelto en mal estado queda «observado».
func (s *BookService) ReturnItems(loanID uint, items []ReturnItemInput, userID uint) (*ReturnResult, error) {
	if len(items) == 0 {
		return nil, errors.New("seleccione los libros que devuelven")
	}
	var loan models.BookLoan
	if err := database.DB.First(&loan, loanID).Error; err != nil {
		return nil, errors.New("entrega no encontrada")
	}
	if loan.VoidedAt != nil {
		return nil, errors.New("la entrega está anulada")
	}
	var suggest []string
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		seen := map[uint]bool{}
		for _, in := range items {
			if seen[in.ItemID] {
				return errors.New("un libro está repetido en la devolución")
			}
			seen[in.ItemID] = true
			var it models.BookLoanItem
			if err := tx.Where("id = ? AND loan_id = ?", in.ItemID, loanID).First(&it).Error; err != nil {
				return errors.New("un libro no pertenece a esta entrega")
			}
			if it.ReturnedAt != nil {
				return errors.New("un libro ya fue devuelto")
			}
			var b models.Book
			if err := tx.First(&b, it.BookID).Error; err != nil {
				return errors.New("libro no encontrado")
			}
			cond := strings.ToLower(strings.TrimSpace(in.Condition))
			if cond == "" {
				cond = "bueno"
			}
			if !bookConditions[cond] {
				return errors.New("el estado del libro no es válido")
			}
			if in.FolioIn < it.FolioOut {
				return fmt.Errorf("el libro %s salió con el folio %d: el folio de regreso no puede ser menor", b.Barcode, it.FolioOut)
			}
			if b.TotalFolios > 0 && in.FolioIn > b.TotalFolios {
				return fmt.Errorf("el libro %s tiene %d folios: el folio de regreso no puede pasar de ese total", b.Barcode, b.TotalFolios)
			}
			notes, err := cleanText(in.Notes, 255, "la observación")
			if err != nil {
				return err
			}
			if cond != "bueno" && notes == "" {
				return fmt.Errorf("explique en qué estado volvió el libro %s", b.Barcode)
			}
			now := time.Now()
			folioIn := in.FolioIn
			it.ReturnedAt, it.FolioIn, it.Condition, it.ReturnNotes = &now, &folioIn, cond, notes
			if userID > 0 {
				it.ReturnedBy = &userID
			}
			if err := tx.Save(&it).Error; err != nil {
				return err
			}
			b.LastFolio = in.FolioIn
			b.Status = models.BookStatusCustodia
			if cond != "bueno" {
				b.Status, b.StatusNote = models.BookStatusObservado, notes
			}
			if err := tx.Save(&b).Error; err != nil {
				return err
			}
			if b.TotalFolios > 0 && b.LastFolio >= b.TotalFolios {
				suggest = append(suggest, b.Barcode)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	dto, err := s.GetLoan(loanID)
	if err != nil {
		return nil, err
	}
	return &ReturnResult{Loan: dto, SuggestArchive: suggest}, nil
}

// VoidLoan anula una entrega registrada por error. Solo si todavía no se devolvió ningún libro; los libros vuelven a
// «en custodia».
func (s *BookService) VoidLoan(id uint, reason string, userID uint) (*LoanDTO, error) {
	reason, err := requiredText(reason, 255, "el motivo", "indique el motivo de la anulación")
	if err != nil {
		return nil, err
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var loan models.BookLoan
		if err := tx.First(&loan, id).Error; err != nil {
			return errors.New("entrega no encontrada")
		}
		if loan.VoidedAt != nil {
			return errors.New("la entrega ya está anulada")
		}
		var items []models.BookLoanItem
		if err := tx.Where("loan_id = ?", id).Find(&items).Error; err != nil {
			return err
		}
		for _, it := range items {
			if it.ReturnedAt != nil {
				return errors.New("ya se devolvieron libros de esta entrega: no se puede anular")
			}
		}
		now := time.Now()
		loan.VoidedAt, loan.VoidReason = &now, reason
		if userID > 0 {
			loan.VoidedBy = &userID
		}
		if err := tx.Save(&loan).Error; err != nil {
			return err
		}
		for _, it := range items {
			if err := tx.Model(&models.Book{}).Where("id = ? AND status = ?", it.BookID, models.BookStatusEntregado).
				Update("status", models.BookStatusCustodia).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetLoan(id)
}

// BookFirmDTO datos del estudio que salen en el cargo de entrega.
type BookFirmDTO struct {
	Name    string `json:"name"`
	LogoURL string `json:"logo_url"`
	RUC     string `json:"ruc"`
}

func (s *BookService) Firm() (*BookFirmDTO, error) {
	cfg, err := NewConfigService().GetFirmConfig()
	if err != nil {
		return nil, err
	}
	return &BookFirmDTO{Name: cfg.Name, LogoURL: cfg.LogoURL, RUC: cfg.RUC}, nil
}
