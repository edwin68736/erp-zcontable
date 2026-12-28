package services

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FormatFiscalCorrelative genera el número visible (ej. B001-00000003).
func FormatFiscalCorrelative(series string, number int) string {
	serie := strings.TrimSpace(strings.ToUpper(series))
	if serie == "" {
		serie = "X"
	}
	if number < 1 {
		number = 1
	}
	return fmt.Sprintf("%s-%08d", serie, number)
}

// NextCorrelativePreview muestra el siguiente número sin reservarlo.
func NextCorrelativePreview(ser *models.FiscalDocumentSeries) string {
	if ser == nil {
		return ""
	}
	return FormatFiscalCorrelative(ser.Series, ser.CurrentNumber+1)
}

type FiscalDocumentSeriesService struct{}

func NewFiscalDocumentSeriesService() *FiscalDocumentSeriesService {
	return &FiscalDocumentSeriesService{}
}

func (s *FiscalDocumentSeriesService) List(activeOnly bool, sunatCode string, area ...string) ([]models.FiscalDocumentSeries, error) {
	q := database.DB.Model(&models.FiscalDocumentSeries{}).Order("area ASC, sunat_code ASC, is_default DESC, series ASC")
	if len(area) > 0 && strings.TrimSpace(area[0]) != "" {
		q = q.Where("area = ?", models.NormalizeProductArea(area[0]))
	}
	if activeOnly {
		q = q.Where("active = ?", true)
	}
	if c := strings.TrimSpace(sunatCode); c != "" {
		q = q.Where("sunat_code = ?", c)
	}
	var list []models.FiscalDocumentSeries
	return list, q.Find(&list).Error
}

func (s *FiscalDocumentSeriesService) GetByID(id uint) (*models.FiscalDocumentSeries, error) {
	var row models.FiscalDocumentSeries
	if err := database.DB.First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

type FiscalDocumentSeriesInput struct {
	Name          string `json:"name"`
	SunatCode     string `json:"sunat_code"`
	Series        string `json:"series"`
	CurrentNumber *int   `json:"current_number"`
	Active        *bool  `json:"active"`
	Description   string `json:"description"`
	// Area: contabilidad | administracion (vacío = no cambia; al crear, contabilidad).
	Area string `json:"area"`
	// IsDefault: serie propuesta por defecto para (área, tipo).
	IsDefault *bool `json:"is_default"`
	// SendsToSunat: las facturas/boletas de esta serie se envían a SUNAT por el facturador.
	SendsToSunat *bool `json:"sends_to_sunat"`
}

// validateSunatSeriesFormat regla de SUNAT para las series que se envían: 4 caracteres; la factura empieza con F y
// la boleta con B.
func validateSunatSeriesFormat(sunatCode, series string) error {
	if len(series) != 4 {
		return errors.New("la serie que se envía a SUNAT debe tener exactamente 4 caracteres (ej. F001, B001)")
	}
	switch sunatCode {
	case "01":
		if series[0] != 'F' {
			return errors.New("la serie de factura debe empezar con F (ej. F001)")
		}
	case "03":
		if series[0] != 'B' {
			return errors.New("la serie de boleta debe empezar con B (ej. B001)")
		}
	case "07":
		// SUNAT: la nota de una factura lleva serie F###; la de una boleta, B### (ej. FC01, BC01).
		if series[0] != 'F' && series[0] != 'B' {
			return errors.New("la serie de nota de crédito debe empezar con F (corrige facturas) o B (corrige boletas), ej. FC01 o BC01")
		}
	}
	return nil
}

// maxIssuedNumber mayor correlativo ya emitido con la serie (0 si no hay).
func (s *FiscalDocumentSeriesService) maxIssuedNumber(seriesID uint) (int, error) {
	var numbers []string
	if err := database.DB.Model(&models.TukifacFiscalReceipt{}).Unscoped().
		Where("fiscal_series_id = ?", seriesID).Pluck("number", &numbers).Error; err != nil {
		return 0, err
	}
	max := 0
	for _, full := range numbers {
		if i := strings.LastIndex(full, "-"); i >= 0 {
			if n, err := strconv.Atoi(full[i+1:]); err == nil && n > max {
				max = n
			}
		}
	}
	return max, nil
}

// setDefault deja una sola serie por defecto para (área, tipo).
func (s *FiscalDocumentSeriesService) setDefault(tx *gorm.DB, row *models.FiscalDocumentSeries) error {
	if err := tx.Model(&models.FiscalDocumentSeries{}).
		Where("area = ? AND sunat_code = ? AND id <> ?", row.Area, row.SunatCode, row.ID).
		Update("is_default", false).Error; err != nil {
		return err
	}
	row.IsDefault = true
	return tx.Model(&models.FiscalDocumentSeries{}).Where("id = ?", row.ID).Update("is_default", true).Error
}

// DefaultFor serie activa por defecto del área y tipo; si ninguna está marcada, la primera activa.
func (s *FiscalDocumentSeriesService) DefaultFor(area, sunatCode string) (*models.FiscalDocumentSeries, error) {
	area = models.NormalizeProductArea(area)
	var row models.FiscalDocumentSeries
	err := database.DB.Where("area = ? AND sunat_code = ? AND active = ?", area, sunatCode, true).
		Order("is_default DESC, id ASC").First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func normalizeSunatCode(code string) (string, error) {
	c := strings.TrimSpace(code)
	switch c {
	case "00", "01", "03", "07":
		return c, nil
	default:
		return "", errors.New("código SUNAT inválido (use 00, 01, 03 o 07)")
	}
}

func normalizeSeriesCode(series string) (string, error) {
	s := strings.TrimSpace(strings.ToUpper(series))
	if s == "" {
		return "", errors.New("la serie es obligatoria")
	}
	if len(s) > 20 {
		return "", errors.New("la serie no puede superar 20 caracteres")
	}
	return s, nil
}

func (s *FiscalDocumentSeriesService) seriesPairExists(sunatCode, series string, excludeID uint) (bool, error) {
	q := database.DB.Model(&models.FiscalDocumentSeries{}).
		Where("sunat_code = ? AND series = ?", sunatCode, series)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func duplicateSeriesError(sunatCode, series string) error {
	return fmt.Errorf("ya existe la serie %s para este tipo de comprobante (SUNAT %s)", series, sunatCode)
}

func (s *FiscalDocumentSeriesService) Create(in *FiscalDocumentSeriesInput) (*models.FiscalDocumentSeries, error) {
	if in == nil {
		return nil, errors.New("datos inválidos")
	}
	sunat, err := normalizeSunatCode(in.SunatCode)
	if err != nil {
		return nil, err
	}
	serie, err := normalizeSeriesCode(in.Series)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errors.New("el nombre es obligatorio")
	}
	cur := 0
	if in.CurrentNumber != nil && *in.CurrentNumber >= 0 {
		cur = *in.CurrentNumber
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	exists, err := s.seriesPairExists(sunat, serie, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, duplicateSeriesError(sunat, serie)
	}
	sends := in.SendsToSunat != nil && *in.SendsToSunat
	if sends {
		if sunat == "00" {
			return nil, errors.New("las notas de venta son internas: no se envían a SUNAT")
		}
		if err := validateSunatSeriesFormat(sunat, serie); err != nil {
			return nil, err
		}
	}
	row := models.FiscalDocumentSeries{
		Name:          name,
		SunatCode:     sunat,
		Series:        serie,
		CurrentNumber: cur,
		Active:        active,
		Description:   strings.TrimSpace(in.Description),
		Area:          models.NormalizeProductArea(in.Area),
		SendsToSunat:  sends,
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(&row).Error; e != nil {
			return e
		}
		// La primera serie de un (área, tipo) queda por defecto; o la que se pida.
		var others int64
		tx.Model(&models.FiscalDocumentSeries{}).
			Where("area = ? AND sunat_code = ? AND id <> ? AND is_default = ?", row.Area, row.SunatCode, row.ID, true).Count(&others)
		if (in.IsDefault != nil && *in.IsDefault) || others == 0 {
			return s.setDefault(tx, &row)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *FiscalDocumentSeriesService) Update(id uint, in *FiscalDocumentSeriesInput) (*models.FiscalDocumentSeries, error) {
	row, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, errors.New("datos inválidos")
	}
	if n := strings.TrimSpace(in.Name); n != "" {
		row.Name = n
	}
	newSunat := row.SunatCode
	if in.SunatCode != "" {
		sunat, err := normalizeSunatCode(in.SunatCode)
		if err != nil {
			return nil, err
		}
		newSunat = sunat
	}
	newSerie := row.Series
	if in.Series != "" {
		serie, err := normalizeSeriesCode(in.Series)
		if err != nil {
			return nil, err
		}
		newSerie = serie
	}
	exists, err := s.seriesPairExists(newSunat, newSerie, row.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, duplicateSeriesError(newSunat, newSerie)
	}
	maxIssued, err := s.maxIssuedNumber(row.ID)
	if err != nil {
		return nil, err
	}
	// Con comprobantes ya emitidos no se cambia la serie ni su tipo: se volvería a numerar lo ya impreso.
	if maxIssued > 0 && (newSunat != row.SunatCode || newSerie != row.Series) {
		return nil, errors.New("esta serie ya emitió comprobantes: no se puede cambiar su código ni su tipo (cree una serie nueva)")
	}
	row.SunatCode = newSunat
	row.Series = newSerie
	if in.CurrentNumber != nil && *in.CurrentNumber >= 0 {
		// Subir el correlativo es libre; bajarlo solo hasta el último número realmente emitido.
		if *in.CurrentNumber < maxIssued {
			return nil, fmt.Errorf("el correlativo no puede ser menor que %d, el último número ya emitido con esta serie", maxIssued)
		}
		row.CurrentNumber = *in.CurrentNumber
	}
	if in.Active != nil {
		row.Active = *in.Active
	}
	if a := strings.TrimSpace(in.Area); a != "" {
		row.Area = models.NormalizeProductArea(a)
	}
	if in.SendsToSunat != nil && *in.SendsToSunat != row.SendsToSunat {
		if *in.SendsToSunat {
			if newSunat == "00" {
				return nil, errors.New("las notas de venta son internas: no se envían a SUNAT")
			}
			if err := validateSunatSeriesFormat(newSunat, newSerie); err != nil {
				return nil, err
			}
			// Una serie que ya numeró comprobantes internos no pasa a SUNAT: esos números nunca se enviaron y,
			// además, la serie pudo usarse antes en SUNAT desde otro sistema.
			if maxIssued > 0 {
				return nil, errors.New("esta serie ya emitió comprobantes internos: cree una serie nueva para enviar a SUNAT")
			}
		} else if maxIssued > 0 {
			return nil, errors.New("esta serie ya emitió comprobantes a SUNAT: no se puede volver interna")
		}
		row.SendsToSunat = *in.SendsToSunat
	}
	row.Description = strings.TrimSpace(in.Description)
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if e := tx.Save(row).Error; e != nil {
			return e
		}
		if in.IsDefault != nil {
			if *in.IsDefault {
				return s.setDefault(tx, row)
			}
			row.IsDefault = false
			return tx.Model(&models.FiscalDocumentSeries{}).Where("id = ?", row.ID).Update("is_default", false).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return row, nil
}

// ReserveNextNumber incrementa el correlativo con bloqueo de fila (transacción).
func (s *FiscalDocumentSeriesService) ReserveNextNumber(seriesID uint) (fullNumber string, issuedNumber int, err error) {
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var e error
		fullNumber, issuedNumber, e = s.ReserveNextNumberTx(tx, seriesID)
		return e
	})
	return fullNumber, issuedNumber, err
}

// ReserveNextNumberTx reserva el correlativo DENTRO de la transacción que crea el comprobante: si algo falla
// después, el número no se pierde (sin saltos en la numeración que se envía a SUNAT).
func (s *FiscalDocumentSeriesService) ReserveNextNumberTx(tx *gorm.DB, seriesID uint) (fullNumber string, issuedNumber int, err error) {
	var ser models.FiscalDocumentSeries
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&ser, seriesID).Error; e != nil {
		return "", 0, e
	}
	if !ser.Active {
		return "", 0, errors.New("la serie está inactiva")
	}
	issuedNumber = ser.CurrentNumber + 1
	ser.CurrentNumber = issuedNumber
	if e := tx.Save(&ser).Error; e != nil {
		return "", 0, e
	}
	return FormatFiscalCorrelative(ser.Series, issuedNumber), issuedNumber, nil
}

// SunatCodeForComprobanteKind mapea kind de emisión a código SUNAT.
func SunatCodeForComprobanteKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "factura":
		return "01"
	case "boleta":
		return "03"
	case "sale_note", "nota_venta", "nv":
		return "00"
	default:
		return ""
	}
}
