package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"miappfiber/config"
	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Constitución de empresas, fase 3: socios, objeto social, checklist, carpeta de adjuntos, plantillas Word y documentos generados.
// Reglas: nada se borra (socios se retiran, adjuntos se retiran con motivo), todo cambio queda en el historial del expediente
// y los archivos viven bajo STORAGE_PATH/incorporation, carpeta que NO se publica (se descargan solo con sesión y permiso).

// ─────────────────────────────── Catálogos ───────────────────────────────

type IncorporationDocType struct {
	Key    string `json:"key"`
	Number int    `json:"number"`
	Label  string `json:"label"`
}

// Documentos que el sistema genera desde una plantilla (hoja ESQUEMA, sección 9.6). Los puntos 2, 3 y 10–13 son archivos o verificaciones.
var incDocTypes = []IncorporationDocType{
	{"matriz", 0, "Matriz de constitución"},
	{"solicitud_reserva", 1, "Solicitud de reserva de nombre"},
	{"objeto_social", 4, "Objeto social"},
	{"dj_aporte_dinero", 5, "Declaración jurada de aporte de dinero"},
	{"inventario_bienes", 6, "Inventario valorado de aporte de bienes"},
	{"beneficiario_final", 7, "Declaración de beneficiario final"},
	{"constancia_acto", 8, "Constancia de acto constitutivo"},
	{"acto_constitutivo", 9, "Acto constitutivo / minuta"},
}

func incDocType(key string) *IncorporationDocType {
	for i := range incDocTypes {
		if incDocTypes[i].Key == key {
			return &incDocTypes[i]
		}
	}
	return nil
}

type IncorporationVarInfo struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Group   string `json:"group"` // expediente | solicitante | socio | aportes
	Example string `json:"example"`
}

// Variables que una plantilla puede usar: se escriben {{clave}} en el Word. Las del grupo «socio» repiten el párrafo o la fila por socio.
var incDocVars = []IncorporationVarInfo{
	{"razon_social", "Razón social", "expediente", "AGRO SUR S.A.C.S."},
	{"tipo_sociedad", "Tipo de sociedad (nombre completo)", "expediente", "SOCIEDAD ANÓNIMA CERRADA SIMPLIFICADA"},
	{"tipo_sociedad_sigla", "Tipo de sociedad (siglas)", "expediente", "S.A.C.S."},
	{"codigo_expediente", "Código del expediente", "expediente", "ZA-4570"},
	{"ciudad", "Ciudad", "expediente", "AREQUIPA"},
	{"capital", "Capital con símbolo", "expediente", "S/ 5,000.00"},
	{"capital_monto", "Capital (solo número)", "expediente", "5,000.00"},
	{"capital_letras", "Capital en letras", "expediente", "CINCO MIL CON 00/100 SOLES"},
	{"fecha_apertura", "Fecha de apertura", "expediente", "26 de noviembre de 2026"},
	{"fecha_hoy", "Fecha de hoy (larga)", "expediente", "29 de diciembre de 2026"},
	{"fecha_hoy_corta", "Fecha de hoy (dd/mm/aaaa)", "expediente", "29/12/2026"},
	{"ruc", "RUC", "expediente", "20612345678"},
	{"notaria", "Notaría", "expediente", "Linares"},
	{"objeto_social", "Objeto social (texto)", "expediente", "Venta de productos agrícolas…"},
	{"solicitante_nombre", "Solicitante: nombre", "solicitante", "Luis Huaman"},
	{"solicitante_documento", "Solicitante: documento", "solicitante", "12345678"},
	{"solicitante_celular", "Solicitante: celular", "solicitante", "999888777"},
	{"solicitante_correo", "Solicitante: correo", "solicitante", "luis@correo.com"},
	{"numero_socios", "Cantidad de socios", "aportes", "2"},
	{"socios_lista", "Nombres de los socios en una frase", "aportes", "Ana Pérez y Luis Huaman"},
	{"socios_detalle", "Socios con documento, uno por línea", "aportes", "Ana Pérez (DNI 12345678)"},
	{"gerente_nombre", "Gerente general: nombre", "aportes", "Ana Pérez"},
	{"gerente_documento", "Gerente general: documento", "aportes", "12345678"},
	{"aporte_dinero_total", "Aporte total en dinero", "aportes", "S/ 5,000.00"},
	{"aporte_dinero_letras", "Aporte total en dinero, en letras", "aportes", "CINCO MIL CON 00/100 SOLES"},
	{"aporte_bienes_total", "Aporte total en bienes", "aportes", "S/ 0.00"},
	{"socio.numero", "Socio: número de orden", "socio", "1"},
	{"socio.nombre", "Socio: nombre completo", "socio", "Ana Pérez"},
	{"socio.documento", "Socio: documento", "socio", "12345678"},
	{"socio.nacionalidad", "Socio: nacionalidad", "socio", "peruana"},
	{"socio.ocupacion", "Socio: ocupación", "socio", "comerciante"},
	{"socio.domicilio", "Socio: domicilio", "socio", "Calle Mercaderes 123"},
	{"socio.estado_civil", "Socio: estado civil", "socio", "casado"},
	{"socio.regimen", "Socio: régimen patrimonial", "socio", "sociedad de gananciales"},
	{"socio.conyuge", "Socio: nombre del cónyuge", "socio", "Luis Huaman"},
	{"socio.conyuge_documento", "Socio: documento del cónyuge", "socio", "87654321"},
	{"socio.porcentaje", "Socio: porcentaje de participación", "socio", "50.00"},
	{"socio.aporte_tipo", "Socio: tipo de aporte", "socio", "dinero"},
	{"socio.aporte", "Socio: monto del aporte", "socio", "S/ 2,500.00"},
	{"socio.aporte_letras", "Socio: aporte en letras", "socio", "DOS MIL QUINIENTOS CON 00/100 SOLES"},
	{"socio.cargo", "Socio: cargo", "socio", "Gerente General"},
}

func incDocVarKnown(name string) bool {
	for _, v := range incDocVars {
		if v.Key == name {
			return true
		}
	}
	return false
}

func incDocVarLabel(name string) string {
	for _, v := range incDocVars {
		if v.Key == name {
			return v.Label
		}
	}
	return name
}

var (
	incCivilStatuses = []IncorporationCatalogItem{
		{Key: "soltero", Label: "Soltero(a)"}, {Key: "casado", Label: "Casado(a)"}, {Key: "conviviente", Label: "Conviviente"},
		{Key: "divorciado", Label: "Divorciado(a)"}, {Key: "viudo", Label: "Viudo(a)"},
	}
	incRegimes = []IncorporationCatalogItem{
		{Key: "gananciales", Label: "Sociedad de gananciales"}, {Key: "separacion", Label: "Separación de patrimonios"},
	}
	incContribKinds = []IncorporationCatalogItem{{Key: "dinero", Label: "Dinero"}, {Key: "bienes", Label: "Bienes"}}
	incAttachKinds  = []IncorporationCatalogItem{
		{Key: "dni_socios", Label: "DNI de socios y cónyuges"}, {Key: "reserva_nombre", Label: "Reserva de nombre"},
		{Key: "expediente_escaneado", Label: "Expediente escaneado"}, {Key: "partida_registral", Label: "Partida registral"},
		{Key: "anotacion_inscripcion", Label: "Anotación de inscripción"}, {Key: "ruc", Label: "Ficha RUC"}, {Key: "otro", Label: "Otro"},
	}
)

var incSocietyNames = map[string][2]string{
	"SACS": {"SOCIEDAD ANÓNIMA CERRADA SIMPLIFICADA", "S.A.C.S."},
	"SAC":  {"SOCIEDAD ANÓNIMA CERRADA", "S.A.C."},
	"SRL":  {"SOCIEDAD COMERCIAL DE RESPONSABILIDAD LIMITADA", "S.R.L."},
	"EIRL": {"EMPRESA INDIVIDUAL DE RESPONSABILIDAD LIMITADA", "E.I.R.L."},
	"SA":   {"SOCIEDAD ANÓNIMA", "S.A."},
}

// Puntos del procedimiento de calidad (hoja ESQUEMA). Se siembran una vez; el estudio puede ajustar los textos.
var incChecklistSeed = []models.IncorporationChecklistItem{
	{Key: "paso0", Group: "inicio", Title: "Elegir la matriz (E.I.R.L. o S.R.L./S.A.C.) y llenarla", Sort: 0},
	{Key: "d1", Group: "notaria", Title: "Solicitud de reserva de nombre", Sort: 10},
	{Key: "d2", Group: "notaria", Title: "Reserva de nombre", Description: "Verificar escritura y vigencia", Sort: 20},
	{Key: "d3", Group: "notaria", Title: "DNI de los socios", Description: "Más los de los cónyuges y la partida si hay separación de bienes", Sort: 30},
	{Key: "d4", Group: "notaria", Title: "Objeto social", Description: "Con el nombre en el encabezado, aprobado por el gerente, máximo 1 000 palabras", Sort: 40},
	{Key: "d5", Group: "notaria", Title: "Declaración jurada de aporte de dinero", Description: "El monto coincide con las letras; datos, firma y huella", Sort: 50},
	{Key: "d6", Group: "notaria", Title: "Inventario valorado de aporte de bienes", Description: "Marca, modelo y serie de cada bien", Sort: 60},
	{Key: "d7", Group: "notaria", Title: "Declaración de beneficiario final", Sort: 70},
	{Key: "d8", Group: "notaria", Title: "Constancia de acto constitutivo", Sort: 80},
	{Key: "d9", Group: "notaria", Title: "Acto constitutivo", Sort: 90},
	{Key: "d10", Group: "registros", Title: "Expediente escaneado", Sort: 100},
	{Key: "d11", Group: "registros", Title: "Partida registral", Sort: 110},
	{Key: "d12", Group: "registros", Title: "Anotación de inscripción", Sort: 120},
	{Key: "d13", Group: "registros", Title: "RUC", Sort: 130},
}

// SeedIncorporationChecklist siembra los puntos del checklist si la tabla está vacía.
func SeedIncorporationChecklist(db *gorm.DB) error {
	var n int64
	if err := db.Model(&models.IncorporationChecklistItem{}).Count(&n).Error; err != nil || n > 0 {
		return err
	}
	items := make([]models.IncorporationChecklistItem, len(incChecklistSeed))
	copy(items, incChecklistSeed)
	for i := range items {
		items[i].Active = true
	}
	return db.Create(&items).Error
}

// ─────────────────────────────── Almacenamiento ───────────────────────────────

func incStorageBase() string {
	base := "./storage"
	if config.AppConfig != nil && config.AppConfig.StoragePath != "" {
		base = config.AppConfig.StoragePath
	}
	return base
}

var incSafeNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func incSafeName(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	stem := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	stem = incSafeNameRe.ReplaceAllString(stem, "_")
	if len(stem) > 60 {
		stem = stem[:60]
	}
	if stem == "" {
		stem = "archivo"
	}
	return stem + ext
}

func incToken() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// IncorporationSaveBlob guarda un archivo bajo STORAGE_PATH/incorporation/<dir>/ y devuelve su ruta relativa a STORAGE_PATH.
func IncorporationSaveBlob(dir, name string, data []byte) (string, error) {
	rel := filepath.ToSlash(filepath.Join("incorporation", dir, incToken()+"_"+incSafeName(name)))
	full := filepath.Join(incStorageBase(), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", errors.New("No se pudo preparar el almacenamiento")
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return "", errors.New("No se pudo guardar el archivo")
	}
	return rel, nil
}

// IncorporationBlobPath ruta absoluta de un archivo guardado, verificando que siga dentro de la carpeta privada.
func IncorporationBlobPath(rel string) (string, error) {
	root := filepath.Join(incStorageBase(), "incorporation")
	full := filepath.Join(incStorageBase(), filepath.FromSlash(rel))
	r, err := filepath.Rel(root, full)
	if err != nil || strings.HasPrefix(r, "..") {
		return "", errors.New("Archivo no encontrado")
	}
	if _, err := os.Stat(full); err != nil {
		return "", errors.New("Archivo no encontrado")
	}
	return full, nil
}

// ─────────────────────────────── Socios ───────────────────────────────

type IncorporationPartnerInput struct {
	Name               string  `json:"name"`
	Document           string  `json:"document"`
	Nationality        string  `json:"nationality"`
	Occupation         string  `json:"occupation"`
	Address            string  `json:"address"`
	CivilStatus        string  `json:"civil_status"`
	PropertyRegime     string  `json:"property_regime"`
	SpouseName         string  `json:"spouse_name"`
	SpouseDocument     string  `json:"spouse_document"`
	SharePercent       float64 `json:"share_percent"`
	ContributionKind   string  `json:"contribution_kind"`
	ContributionAmount float64 `json:"contribution_amount"`
	IsManager          bool    `json:"is_manager"`
}

var incDocNumberRe = regexp.MustCompile(`^[A-Za-z0-9]{6,20}$`)

func incTrim(s string, max int, what string) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max {
		return "", fmt.Errorf("%s es demasiado largo (hasta %d caracteres)", what, max)
	}
	return s, nil
}

func normalizePartner(in IncorporationPartnerInput) (IncorporationPartnerInput, error) {
	var err error
	if in.Name, err = incTrim(in.Name, 150, "El nombre"); err != nil {
		return in, err
	}
	if in.Name == "" {
		return in, errors.New("El nombre del socio es obligatorio")
	}
	if in.Document, err = incTrim(in.Document, 20, "El documento"); err != nil {
		return in, err
	}
	if in.Document != "" && !incDocNumberRe.MatchString(in.Document) {
		return in, errors.New("El documento debe tener entre 6 y 20 letras o números")
	}
	if in.SpouseDocument, err = incTrim(in.SpouseDocument, 20, "El documento del cónyuge"); err != nil {
		return in, err
	}
	if in.SpouseDocument != "" && !incDocNumberRe.MatchString(in.SpouseDocument) {
		return in, errors.New("El documento del cónyuge debe tener entre 6 y 20 letras o números")
	}
	for _, f := range []struct {
		p    *string
		max  int
		what string
	}{{&in.Nationality, 40, "La nacionalidad"}, {&in.Occupation, 80, "La ocupación"}, {&in.Address, 200, "El domicilio"}, {&in.SpouseName, 150, "El nombre del cónyuge"}} {
		if *f.p, err = incTrim(*f.p, f.max, f.what); err != nil {
			return in, err
		}
	}
	if in.CivilStatus != "" && !catalogHas(incCivilStatuses, in.CivilStatus) {
		return in, errors.New("Estado civil no válido")
	}
	if in.PropertyRegime != "" {
		if in.CivilStatus != "casado" {
			return in, errors.New("El régimen patrimonial solo aplica a socios casados")
		}
		if !catalogHas(incRegimes, in.PropertyRegime) {
			return in, errors.New("Régimen patrimonial no válido")
		}
	}
	if in.CivilStatus != "casado" && in.CivilStatus != "conviviente" {
		in.SpouseName, in.SpouseDocument = "", ""
	}
	if in.SharePercent < 0 || in.SharePercent > 100 || math.IsNaN(in.SharePercent) {
		return in, errors.New("El porcentaje debe estar entre 0 y 100")
	}
	in.SharePercent = round2(in.SharePercent)
	if in.ContributionKind != "" && !catalogHas(incContribKinds, in.ContributionKind) {
		return in, errors.New("Tipo de aporte no válido")
	}
	if in.ContributionAmount < 0 || math.IsNaN(in.ContributionAmount) || in.ContributionAmount > 1e12 {
		return in, errors.New("El aporte no es válido")
	}
	in.ContributionAmount = round2(in.ContributionAmount)
	if in.ContributionAmount > 0 && in.ContributionKind == "" {
		in.ContributionKind = "dinero"
	}
	return in, nil
}

func (s *IncorporationService) ListPartners(fileID uint) ([]models.IncorporationPartner, error) {
	var rows []models.IncorporationPartner
	err := database.DB.Where("file_id = ? AND removed_at IS NULL", fileID).Order("sort ASC, id ASC").Find(&rows).Error
	return rows, err
}

// SavePartner crea (id = 0) o edita un socio del expediente.
func (s *IncorporationService) SavePartner(fileID, id uint, in IncorporationPartnerInput, userID uint) error {
	in, err := normalizePartner(in)
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		var others []models.IncorporationPartner
		if err := tx.Where("file_id = ? AND removed_at IS NULL AND id <> ?", f.ID, id).Find(&others).Error; err != nil {
			return err
		}
		total := in.SharePercent
		for _, o := range others {
			total += o.SharePercent
		}
		if total > 100.004 {
			return fmt.Errorf("Los porcentajes sumarían %.2f %%; no pueden pasar de 100 %%", total)
		}
		var p models.IncorporationPartner
		isNew := id == 0
		if isNew {
			p = models.IncorporationPartner{FileID: f.ID, Sort: len(others) + 1, CreatedBy: &userID}
		} else if err := tx.Where("id = ? AND file_id = ? AND removed_at IS NULL", id, f.ID).First(&p).Error; err != nil {
			return errors.New("Socio no encontrado")
		}
		p.Name, p.Document, p.Nationality, p.Occupation, p.Address = in.Name, in.Document, in.Nationality, in.Occupation, in.Address
		p.CivilStatus, p.PropertyRegime, p.SpouseName, p.SpouseDocument = in.CivilStatus, in.PropertyRegime, in.SpouseName, in.SpouseDocument
		p.SharePercent, p.ContributionKind, p.ContributionAmount, p.IsManager = in.SharePercent, in.ContributionKind, in.ContributionAmount, in.IsManager
		if err := tx.Save(&p).Error; err != nil {
			return err
		}
		verb := "editado"
		if isNew {
			verb = "agregado"
		}
		return incAudit(tx, f.ID, userID, "partner", "", fmt.Sprintf("Socio %s: %s (%.2f %%)", verb, p.Name, p.SharePercent))
	})
}

// RemovePartner retira a un socio (queda en el historial; no se borra).
func (s *IncorporationService) RemovePartner(fileID, id uint, userID uint) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		var p models.IncorporationPartner
		if err := tx.Where("id = ? AND file_id = ? AND removed_at IS NULL", id, f.ID).First(&p).Error; err != nil {
			return errors.New("Socio no encontrado")
		}
		now := time.Now()
		if err := tx.Model(&p).Update("removed_at", now).Error; err != nil {
			return err
		}
		return incAudit(tx, f.ID, userID, "partner", "", "Socio retirado: "+p.Name)
	})
}

// ─────────────────────────────── Checklist ───────────────────────────────

type IncorporationChecklistDTO struct {
	Key         string  `json:"key"`
	Group       string  `json:"group"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Checked     bool    `json:"checked"`
	CheckedBy   string  `json:"checked_by,omitempty"`
	CheckedAt   *string `json:"checked_at,omitempty"`
	Note        string  `json:"note"`
}

func (s *IncorporationService) GetChecklist(fileID uint) ([]IncorporationChecklistDTO, error) {
	var items []models.IncorporationChecklistItem
	if err := database.DB.Where("active = ?", true).Order("sort ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	var checks []models.IncorporationFileCheck
	if err := database.DB.Where("file_id = ?", fileID).Find(&checks).Error; err != nil {
		return nil, err
	}
	byItem := map[uint]models.IncorporationFileCheck{}
	uids := map[uint]bool{}
	for _, c := range checks {
		byItem[c.ItemID] = c
		uids[c.CheckedBy] = true
	}
	names := userNames(database.DB, uids)
	out := make([]IncorporationChecklistDTO, 0, len(items))
	for _, it := range items {
		d := IncorporationChecklistDTO{Key: it.Key, Group: it.Group, Title: it.Title, Description: it.Description}
		if c, ok := byItem[it.ID]; ok {
			at := c.CheckedAt.Format(time.RFC3339)
			d.Checked, d.CheckedBy, d.CheckedAt, d.Note = true, names[c.CheckedBy], &at, c.Note
		}
		out = append(out, d)
	}
	return out, nil
}

// SetCheck marca o desmarca un punto del checklist.
func (s *IncorporationService) SetCheck(fileID uint, key string, checked bool, note string, userID uint) error {
	note, err := incTrim(note, 255, "La nota")
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		var item models.IncorporationChecklistItem
		if err := tx.Where("`key` = ?", key).First(&item).Error; err != nil {
			return errors.New("Punto del checklist no encontrado")
		}
		var cur models.IncorporationFileCheck
		found := tx.Where("file_id = ? AND item_id = ?", f.ID, item.ID).First(&cur).Error == nil
		switch {
		case checked && !found:
			cur = models.IncorporationFileCheck{FileID: f.ID, ItemID: item.ID, CheckedBy: userID, CheckedAt: time.Now(), Note: note}
			if err := tx.Create(&cur).Error; err != nil {
				return err
			}
			return incAudit(tx, f.ID, userID, "checklist", "", "Verificado: "+item.Title)
		case checked && found:
			return tx.Model(&cur).Update("note", note).Error
		case !checked && found:
			if err := tx.Delete(&cur).Error; err != nil {
				return err
			}
			return incAudit(tx, f.ID, userID, "checklist", "", "Verificación quitada: "+item.Title)
		}
		return nil
	})
}

// ─────────────────────────────── Adjuntos ───────────────────────────────

type IncorporationAttachmentDTO struct {
	ID         uint    `json:"id"`
	Kind       string  `json:"kind"`
	KindLabel  string  `json:"kind_label"`
	Name       string  `json:"name"`
	Size       int64   `json:"size"`
	UploadedBy string  `json:"uploaded_by"`
	CreatedAt  string  `json:"created_at"`
	VoidedAt   *string `json:"voided_at,omitempty"`
	VoidReason string  `json:"void_reason,omitempty"`
}

func (s *IncorporationService) ListAttachments(fileID uint) ([]IncorporationAttachmentDTO, error) {
	var rows []models.IncorporationAttachment
	if err := database.DB.Where("file_id = ?", fileID).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	uids := map[uint]bool{}
	for _, r := range rows {
		uids[r.UploadedBy] = true
	}
	names := userNames(database.DB, uids)
	out := make([]IncorporationAttachmentDTO, 0, len(rows))
	for _, r := range rows {
		d := IncorporationAttachmentDTO{ID: r.ID, Kind: r.Kind, KindLabel: catalogLabel(incAttachKinds, r.Kind), Name: r.Name, Size: r.Size, UploadedBy: names[r.UploadedBy], CreatedAt: r.CreatedAt.Format(time.RFC3339), VoidReason: r.VoidReason}
		if r.VoidedAt != nil {
			v := r.VoidedAt.Format(time.RFC3339)
			d.VoidedAt = &v
		}
		out = append(out, d)
	}
	return out, nil
}

var incAttachExts = map[string]bool{".pdf": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".doc": true, ".docx": true}

const IncorporationMaxAttachment = 15 << 20

// AddAttachment guarda un archivo en la carpeta del expediente.
func (s *IncorporationService) AddAttachment(fileID uint, kind, name string, data []byte, userID uint) error {
	if !catalogHas(incAttachKinds, kind) {
		return errors.New("Elija qué tipo de documento es")
	}
	name = strings.TrimSpace(filepath.Base(name))
	if !incAttachExts[strings.ToLower(filepath.Ext(name))] {
		return errors.New("Formato no permitido: use PDF, imagen (PNG, JPG, WEBP) o Word")
	}
	if len(data) == 0 || len(data) > IncorporationMaxAttachment {
		return errors.New("El archivo está vacío o pesa más de 15 MB")
	}
	if len([]rune(name)) > 200 {
		return errors.New("El nombre del archivo es demasiado largo")
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		rel, err := IncorporationSaveBlob(fmt.Sprintf("files/%d", f.ID), name, data)
		if err != nil {
			return err
		}
		a := models.IncorporationAttachment{FileID: f.ID, Kind: kind, Name: name, StoredPath: rel, Size: int64(len(data)), UploadedBy: userID}
		if err := tx.Create(&a).Error; err != nil {
			_ = os.Remove(filepath.Join(incStorageBase(), filepath.FromSlash(rel)))
			return err
		}
		return incAudit(tx, f.ID, userID, "attachment", "", fmt.Sprintf("Archivo agregado: %s (%s)", name, catalogLabel(incAttachKinds, kind)))
	})
}

// VoidAttachment retira un archivo de la carpeta (queda guardado, tachado y con su motivo).
func (s *IncorporationService) VoidAttachment(fileID, id uint, reason string, userID uint) error {
	reason, err := incTrim(reason, 255, "El motivo")
	if err != nil {
		return err
	}
	if reason == "" {
		return errors.New("Explique el motivo")
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		var a models.IncorporationAttachment
		if err := tx.Where("id = ? AND file_id = ? AND voided_at IS NULL", id, f.ID).First(&a).Error; err != nil {
			return errors.New("Archivo no encontrado")
		}
		now := time.Now()
		if err := tx.Model(&a).Updates(map[string]interface{}{"voided_at": now, "voided_by": userID, "void_reason": reason}).Error; err != nil {
			return err
		}
		return incAudit(tx, f.ID, userID, "attachment_void", "", fmt.Sprintf("Archivo retirado: %s · %s", a.Name, reason))
	})
}

// AttachmentFile ruta y nombre de un adjunto para descargarlo.
func (s *IncorporationService) AttachmentFile(fileID, id uint) (string, string, error) {
	var a models.IncorporationAttachment
	if err := database.DB.Where("id = ? AND file_id = ?", id, fileID).First(&a).Error; err != nil {
		return "", "", errors.New("Archivo no encontrado")
	}
	p, err := IncorporationBlobPath(a.StoredPath)
	return p, a.Name, err
}

// ─────────────────────────────── Plantillas ───────────────────────────────

type IncorporationTemplateVersionDTO struct {
	ID         uint     `json:"id"`
	Version    int      `json:"version"`
	FileName   string   `json:"file_name"`
	Size       int64    `json:"size"`
	Variables  []string `json:"variables"`
	Notes      string   `json:"notes"`
	UploadedBy string   `json:"uploaded_by"`
	CreatedAt  string   `json:"created_at"`
}

type IncorporationTemplateDTO struct {
	ID          uint                              `json:"id"`
	DocKey      string                            `json:"doc_key"`
	SocietyType string                            `json:"society_type"`
	Versions    []IncorporationTemplateVersionDTO `json:"versions"` // la primera es la vigente
}

type IncorporationTemplatesDTO struct {
	Docs         []IncorporationDocType     `json:"docs"`
	SocietyTypes []IncorporationCatalogItem `json:"society_types"`
	Variables    []IncorporationVarInfo     `json:"variables"`
	Templates    []IncorporationTemplateDTO `json:"templates"`
}

func incSocietyTypeItems() []IncorporationCatalogItem {
	return []IncorporationCatalogItem{
		{Key: "", Label: "Todos los tipos"}, {Key: "SACS", Label: "S.A.C.S."}, {Key: "SAC", Label: "S.A.C."},
		{Key: "SRL", Label: "S.R.L."}, {Key: "EIRL", Label: "E.I.R.L."}, {Key: "SA", Label: "S.A."},
	}
}

func (s *IncorporationService) ListTemplates() (*IncorporationTemplatesDTO, error) {
	var tpls []models.IncorporationTemplate
	if err := database.DB.Order("doc_key ASC, society_type ASC").Find(&tpls).Error; err != nil {
		return nil, err
	}
	var vers []models.IncorporationTemplateVersion
	if err := database.DB.Order("version DESC").Find(&vers).Error; err != nil {
		return nil, err
	}
	uids := map[uint]bool{}
	for _, v := range vers {
		uids[v.UploadedBy] = true
	}
	names := userNames(database.DB, uids)
	byTpl := map[uint][]IncorporationTemplateVersionDTO{}
	for _, v := range vers {
		vars := v.Variables
		if vars == nil {
			vars = []string{}
		}
		byTpl[v.TemplateID] = append(byTpl[v.TemplateID], IncorporationTemplateVersionDTO{ID: v.ID, Version: v.Version, FileName: v.FileName, Size: v.Size, Variables: vars, Notes: v.Notes, UploadedBy: names[v.UploadedBy], CreatedAt: v.CreatedAt.Format(time.RFC3339)})
	}
	out := &IncorporationTemplatesDTO{Docs: incDocTypes, SocietyTypes: incSocietyTypeItems(), Variables: incDocVars, Templates: []IncorporationTemplateDTO{}}
	for _, t := range tpls {
		out.Templates = append(out.Templates, IncorporationTemplateDTO{ID: t.ID, DocKey: t.DocKey, SocietyType: t.SocietyType, Versions: byTpl[t.ID]})
	}
	return out, nil
}

const IncorporationMaxTemplate = 5 << 20

// UploadTemplate sube una versión nueva de la plantilla de un documento para un tipo de sociedad. Devuelve los avisos
// (variables que el sistema no conoce) sin impedir la subida.
func (s *IncorporationService) UploadTemplate(docKey, societyType, notes, fileName string, data []byte, userID uint) ([]string, error) {
	if incDocType(docKey) == nil {
		return nil, errors.New("Elija el documento de la plantilla")
	}
	societyType = strings.ToUpper(strings.TrimSpace(societyType))
	if societyType != "" && !incSocietyTypes[societyType] {
		return nil, errors.New("Tipo de sociedad no válido")
	}
	notes, err := incTrim(notes, 255, "La nota")
	if err != nil {
		return nil, err
	}
	fileName = strings.TrimSpace(filepath.Base(fileName))
	if strings.ToLower(filepath.Ext(fileName)) != ".docx" {
		return nil, errors.New("La plantilla debe ser un archivo de Word (.docx)")
	}
	if len(data) == 0 || len(data) > IncorporationMaxTemplate {
		return nil, errors.New("El archivo está vacío o pesa más de 5 MB")
	}
	vars, err := DocxVariables(data)
	if err != nil {
		return nil, err
	}
	warnings := []string{}
	for _, v := range vars {
		if !incDocVarKnown(v) {
			warnings = append(warnings, "La variable {{"+v+"}} no existe: revise cómo está escrita")
		}
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var t models.IncorporationTemplate
		if err := tx.Where("doc_key = ? AND society_type = ?", docKey, societyType).First(&t).Error; err != nil {
			t = models.IncorporationTemplate{DocKey: docKey, SocietyType: societyType}
			if err := tx.Create(&t).Error; err != nil {
				return err
			}
		}
		var last models.IncorporationTemplateVersion
		next := 1
		if tx.Where("template_id = ?", t.ID).Order("version DESC").First(&last).Error == nil {
			next = last.Version + 1
		}
		rel, err := IncorporationSaveBlob("templates", fmt.Sprintf("%s_%s_v%d.docx", docKey, strings.ToLower(societyType), next), data)
		if err != nil {
			return err
		}
		v := models.IncorporationTemplateVersion{TemplateID: t.ID, Version: next, FileName: fileName, StoredPath: rel, Size: int64(len(data)), Variables: vars, Notes: notes, UploadedBy: userID}
		if err := tx.Create(&v).Error; err != nil {
			_ = os.Remove(filepath.Join(incStorageBase(), filepath.FromSlash(rel)))
			return err
		}
		return nil
	})
	return warnings, err
}

// TemplateVersionFile ruta y nombre del archivo de una versión de plantilla.
func (s *IncorporationService) TemplateVersionFile(versionID uint) (string, string, error) {
	var v models.IncorporationTemplateVersion
	if err := database.DB.First(&v, versionID).Error; err != nil {
		return "", "", errors.New("Plantilla no encontrada")
	}
	p, err := IncorporationBlobPath(v.StoredPath)
	return p, v.FileName, err
}

// SampleTemplate .docx de ejemplo de un documento: usa las variables disponibles y NO contiene texto legal (D22: lo entrega el estudio).
func (s *IncorporationService) SampleTemplate(docKey string) ([]byte, string, error) {
	dt := incDocType(docKey)
	if dt == nil {
		return nil, "", errors.New("Documento no encontrado")
	}
	lines := []string{
		strings.ToUpper(dt.Label) + " — {{razon_social}}",
		"Texto de ejemplo: reemplácelo por el formato legal del estudio y conserve las variables entre llaves dobles.",
		"Expediente {{codigo_expediente}} · {{tipo_sociedad}} · Capital {{capital}} ({{capital_letras}}) · {{ciudad}}, {{fecha_hoy}}",
		"Socio {{socio.numero}}: {{socio.nombre}}, documento {{socio.documento}}, participación {{socio.porcentaje}} %, aporte {{socio.aporte}}",
		"Objeto social: {{objeto_social}}",
	}
	return BuildSampleDocx(lines), "plantilla-ejemplo-" + docKey + ".docx", nil
}

// ─────────────────────────────── Generación ───────────────────────────────

// IncorporationDocProblems avisos que impiden generar el documento salvo que se fuerce.
type IncorporationDocProblems struct{ Problems []string }

func (e *IncorporationDocProblems) Error() string {
	return "Faltan datos para generar el documento"
}

type IncorporationGeneratedDTO struct {
	ID          uint   `json:"id"`
	DocKey      string `json:"doc_key"`
	Label       string `json:"label"`
	Name        string `json:"name"`
	Version     int    `json:"version"`
	Forced      bool   `json:"forced"`
	GeneratedBy string `json:"generated_by"`
	CreatedAt   string `json:"created_at"`
}

type IncorporationAvailableDocDTO struct {
	IncorporationDocType
	Available bool `json:"available"` // hay plantilla vigente para el tipo de sociedad del expediente
	Version   int  `json:"version"`
}

func incMoney(v float64) string { return "S/ " + incNumber(v) }

func incNumber(v float64) string {
	s := fmt.Sprintf("%.2f", math.Abs(v))
	parts := strings.SplitN(s, ".", 2)
	in := parts[0]
	var b strings.Builder
	for i, c := range in {
		if i > 0 && (len(in)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String() + "." + parts[1]
}

var incMonths = []string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}

func incLongDate(t time.Time) string {
	return fmt.Sprintf("%d de %s de %d", t.Day(), incMonths[t.Month()-1], t.Year())
}

func incWordCount(s string) int { return len(strings.Fields(s)) }

func incJoinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " y " + names[len(names)-1]
}

// buildDocVars arma las variables del expediente y las filas por socio.
func (s *IncorporationService) buildDocVars(f *models.IncorporationFile, partners []models.IncorporationPartner) (map[string]string, []map[string]string, error) {
	var plan models.IncorporationPlan
	if err := database.DB.First(&plan, f.PlanID).Error; err != nil {
		return nil, nil, errors.New("Plan no encontrado")
	}
	var ap models.IncorporationApplicant
	database.DB.First(&ap, f.ApplicantID)
	notary := ""
	if f.NotaryID != nil {
		var n models.Notary
		if database.DB.First(&n, *f.NotaryID).Error == nil {
			notary = n.Name
		}
	}
	soc := incSocietyNames[f.SocietyType]
	today := todayLima()
	v := map[string]string{
		"razon_social": f.BusinessName, "tipo_sociedad": soc[0], "tipo_sociedad_sigla": soc[1],
		"codigo_expediente": fmt.Sprintf("%s-%d", plan.Code, f.Number), "ciudad": f.Province,
		"fecha_apertura": incLongDate(f.OpenedAt), "fecha_hoy": incLongDate(today), "fecha_hoy_corta": today.Format("02/01/2006"),
		"ruc": f.RUC, "notaria": notary, "objeto_social": strings.TrimSpace(f.CorporatePurpose),
		"solicitante_nombre": ap.Name, "solicitante_documento": ap.Document, "solicitante_celular": ap.Phone, "solicitante_correo": ap.Email,
		"numero_socios": fmt.Sprintf("%d", len(partners)),
	}
	if f.Capital != nil && *f.Capital > 0 {
		v["capital"], v["capital_monto"], v["capital_letras"] = incMoney(*f.Capital), incNumber(*f.Capital), AmountInWords(*f.Capital, "PEN")
	}
	var names, details []string
	var dinero, bienes float64
	rows := make([]map[string]string, 0, len(partners))
	for i, p := range partners {
		names = append(names, p.Name)
		d := p.Name
		if p.Document != "" {
			d += " (documento " + p.Document + ")"
		}
		details = append(details, d)
		switch p.ContributionKind {
		case "dinero":
			dinero += p.ContributionAmount
		case "bienes":
			bienes += p.ContributionAmount
		}
		role := "Socio"
		if p.IsManager {
			role = "Gerente General"
			if v["gerente_nombre"] == "" {
				v["gerente_nombre"], v["gerente_documento"] = p.Name, p.Document
			}
		}
		aporte, aporteL := "", ""
		if p.ContributionAmount > 0 {
			aporte, aporteL = incMoney(p.ContributionAmount), AmountInWords(p.ContributionAmount, "PEN")
		}
		regime := catalogLabel(incRegimes, p.PropertyRegime)
		if p.PropertyRegime == "" {
			regime = ""
		}
		civil := ""
		if p.CivilStatus != "" {
			civil = strings.ToLower(strings.TrimSuffix(catalogLabel(incCivilStatuses, p.CivilStatus), "(a)"))
		}
		rows = append(rows, map[string]string{
			"socio.numero": fmt.Sprintf("%d", i+1), "socio.nombre": p.Name, "socio.documento": p.Document, "socio.nacionalidad": p.Nationality,
			"socio.ocupacion": p.Occupation, "socio.domicilio": p.Address, "socio.estado_civil": civil, "socio.regimen": strings.ToLower(regime),
			"socio.conyuge": p.SpouseName, "socio.conyuge_documento": p.SpouseDocument, "socio.porcentaje": fmt.Sprintf("%.2f", p.SharePercent),
			"socio.aporte_tipo": p.ContributionKind, "socio.aporte": aporte, "socio.aporte_letras": aporteL, "socio.cargo": role,
		})
	}
	v["socios_lista"], v["socios_detalle"] = incJoinNames(names), strings.Join(details, "\n")
	v["aporte_dinero_total"], v["aporte_bienes_total"] = incMoney(dinero), incMoney(bienes)
	if dinero > 0 {
		v["aporte_dinero_letras"] = AmountInWords(dinero, "PEN")
	}
	return v, rows, nil
}

// templateFor busca la plantilla vigente del documento para el tipo de sociedad (o la de «todos los tipos»).
func (s *IncorporationService) templateFor(docKey, society string) (*models.IncorporationTemplateVersion, error) {
	for _, soc := range []string{society, ""} {
		var t models.IncorporationTemplate
		if err := database.DB.Where("doc_key = ? AND society_type = ?", docKey, soc).First(&t).Error; err != nil {
			continue
		}
		var v models.IncorporationTemplateVersion
		if err := database.DB.Where("template_id = ?", t.ID).Order("version DESC").First(&v).Error; err == nil {
			return &v, nil
		}
	}
	return nil, nil
}

// GenerateDocument llena la plantilla vigente con los datos del expediente. Si faltan datos devuelve *IncorporationDocProblems
// (a menos que force sea true: entonces se genera igual y queda anotado).
func (s *IncorporationService) GenerateDocument(fileID uint, docKey string, force bool, userID uint) (*models.IncorporationGeneratedDoc, error) {
	dt := incDocType(docKey)
	if dt == nil {
		return nil, errors.New("Documento no encontrado")
	}
	var f models.IncorporationFile
	if err := database.DB.First(&f, fileID).Error; err != nil {
		return nil, errors.New("Expediente no encontrado")
	}
	if f.Status == models.IncorporationStatusAnulado {
		return nil, errors.New("El expediente está anulado")
	}
	ver, err := s.templateFor(docKey, f.SocietyType)
	if err != nil {
		return nil, err
	}
	if ver == nil {
		return nil, fmt.Errorf("No hay plantilla de «%s» para este tipo de sociedad. Súbala en Plantillas de documentos", dt.Label)
	}
	path, err := IncorporationBlobPath(ver.StoredPath)
	if err != nil {
		return nil, errors.New("No se encontró el archivo de la plantilla; vuelva a subirlo")
	}
	tpl, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("No se pudo leer la plantilla")
	}
	partners, err := s.ListPartners(fileID)
	if err != nil {
		return nil, err
	}
	vals, rows, err := s.buildDocVars(&f, partners)
	if err != nil {
		return nil, err
	}
	out, rep, err := DocxMerge(tpl, vals, rows, incDocVarKnown)
	if err != nil {
		return nil, err
	}
	problems := incDocProblems(&f, partners, rep)
	if len(problems) > 0 && !force {
		return nil, &IncorporationDocProblems{Problems: problems}
	}
	code := vals["codigo_expediente"]
	// Sin punto al final de la razón social (S.A.C.S.) para que no quede «S.A.C.S..docx».
	base := fmt.Sprintf("%s - %s - %s", dt.Label, code, strings.TrimRight(strings.TrimSpace(f.BusinessName), ". "))
	name := incSafeName(base + ".docx")
	rel, err := IncorporationSaveBlob(fmt.Sprintf("files/%d/generated", f.ID), name, out)
	if err != nil {
		return nil, err
	}
	g := models.IncorporationGeneratedDoc{FileID: f.ID, DocKey: docKey, VersionID: ver.ID, Version: ver.Version, Name: base + ".docx", StoredPath: rel, Forced: len(problems) > 0, GeneratedBy: userID}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&g).Error; err != nil {
			return err
		}
		return incAudit(tx, f.ID, userID, "document", "", fmt.Sprintf("Documento generado: %s (plantilla v%d)", dt.Label, ver.Version))
	})
	if err != nil {
		_ = os.Remove(filepath.Join(incStorageBase(), filepath.FromSlash(rel)))
		return nil, err
	}
	return &g, nil
}

// incDocProblems revisa que el documento salga completo y coherente: datos vacíos, variables mal escritas, socios y montos.
func incDocProblems(f *models.IncorporationFile, partners []models.IncorporationPartner, rep *DocxReport) []string {
	var out []string
	used := map[string]bool{}
	for _, u := range rep.Used {
		used[u] = true
	}
	usesPartner, usesContribution := false, false
	for u := range used {
		if strings.HasPrefix(u, "socio.") {
			usesPartner = true
		}
		if strings.HasPrefix(u, "socio.aporte") || strings.HasPrefix(u, "aporte_") {
			usesContribution = true
		}
	}
	for _, u := range rep.Unknown {
		out = append(out, "La plantilla usa una variable que no existe: {{"+u+"}}")
	}
	for _, e := range rep.Empty {
		out = append(out, "Falta el dato: "+incDocVarLabel(e))
	}
	if rep.NoRows {
		out = append(out, "La plantilla repite datos por socio, pero el expediente no tiene socios")
	}
	if used["objeto_social"] {
		if n := incWordCount(f.CorporatePurpose); n > 1000 {
			out = append(out, fmt.Sprintf("El objeto social tiene %d palabras; el máximo es 1 000", n))
		}
	}
	if usesPartner && len(partners) > 0 {
		var pct, contrib float64
		for i, p := range partners {
			pct += p.SharePercent
			contrib += p.ContributionAmount
			if used["socio.documento"] && p.Document == "" {
				out = append(out, fmt.Sprintf("Al socio %d (%s) le falta el documento", i+1, p.Name))
			}
		}
		if used["socio.porcentaje"] && math.Abs(pct-100) > 0.01 {
			out = append(out, fmt.Sprintf("Los porcentajes de los socios suman %.2f %%; deben sumar 100 %%", pct))
		}
		if usesContribution && f.Capital != nil && math.Abs(contrib-*f.Capital) > 0.01 {
			out = append(out, fmt.Sprintf("Los aportes de los socios (%s) no coinciden con el capital (%s)", incMoney(contrib), incMoney(*f.Capital)))
		}
	}
	sort.Strings(out)
	return out
}

func (s *IncorporationService) ListGenerated(fileID uint) ([]IncorporationGeneratedDTO, error) {
	var rows []models.IncorporationGeneratedDoc
	if err := database.DB.Where("file_id = ?", fileID).Order("id DESC").Limit(100).Find(&rows).Error; err != nil {
		return nil, err
	}
	uids := map[uint]bool{}
	for _, r := range rows {
		uids[r.GeneratedBy] = true
	}
	names := userNames(database.DB, uids)
	out := make([]IncorporationGeneratedDTO, 0, len(rows))
	for _, r := range rows {
		label := r.DocKey
		if dt := incDocType(r.DocKey); dt != nil {
			label = dt.Label
		}
		out = append(out, IncorporationGeneratedDTO{ID: r.ID, DocKey: r.DocKey, Label: label, Name: r.Name, Version: r.Version, Forced: r.Forced, GeneratedBy: names[r.GeneratedBy], CreatedAt: r.CreatedAt.Format(time.RFC3339)})
	}
	return out, nil
}

func (s *IncorporationService) GeneratedFile(fileID, id uint) (string, string, error) {
	var g models.IncorporationGeneratedDoc
	if err := database.DB.Where("id = ? AND file_id = ?", id, fileID).First(&g).Error; err != nil {
		return "", "", errors.New("Documento no encontrado")
	}
	p, err := IncorporationBlobPath(g.StoredPath)
	return p, g.Name, err
}

// ─────────────────────────────── Paquete de la pestaña «Documentos» ───────────────────────────────

type IncorporationDocsDTO struct {
	CorporatePurpose string                         `json:"corporate_purpose"`
	PurposeWords     int                            `json:"purpose_words"`
	Partners         []models.IncorporationPartner  `json:"partners"`
	Checklist        []IncorporationChecklistDTO    `json:"checklist"`
	Attachments      []IncorporationAttachmentDTO   `json:"attachments"`
	Generated        []IncorporationGeneratedDTO    `json:"generated"`
	Available        []IncorporationAvailableDocDTO `json:"available"`
	CivilStatuses    []IncorporationCatalogItem     `json:"civil_statuses"`
	Regimes          []IncorporationCatalogItem     `json:"regimes"`
	ContribKinds     []IncorporationCatalogItem     `json:"contribution_kinds"`
	AttachKinds      []IncorporationCatalogItem     `json:"attachment_kinds"`
	PDFAvailable     bool                           `json:"pdf_available"` // el servidor puede entregar los documentos generados en PDF
}

func (s *IncorporationService) GetDocs(fileID uint) (*IncorporationDocsDTO, error) {
	var f models.IncorporationFile
	if err := database.DB.First(&f, fileID).Error; err != nil {
		return nil, errors.New("Expediente no encontrado")
	}
	d := &IncorporationDocsDTO{CorporatePurpose: f.CorporatePurpose, PurposeWords: incWordCount(f.CorporatePurpose),
		CivilStatuses: incCivilStatuses, Regimes: incRegimes, ContribKinds: incContribKinds, AttachKinds: incAttachKinds, PDFAvailable: IncorporationPDFAvailable()}
	var err error
	if d.Partners, err = s.ListPartners(fileID); err != nil {
		return nil, err
	}
	if d.Checklist, err = s.GetChecklist(fileID); err != nil {
		return nil, err
	}
	if d.Attachments, err = s.ListAttachments(fileID); err != nil {
		return nil, err
	}
	if d.Generated, err = s.ListGenerated(fileID); err != nil {
		return nil, err
	}
	d.Available = []IncorporationAvailableDocDTO{}
	for _, dt := range incDocTypes {
		a := IncorporationAvailableDocDTO{IncorporationDocType: dt}
		if v, err := s.templateFor(dt.Key, f.SocietyType); err == nil && v != nil {
			a.Available, a.Version = true, v.Version
		}
		d.Available = append(d.Available, a)
	}
	return d, nil
}
