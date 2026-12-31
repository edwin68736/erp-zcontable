package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Constitución de empresas, fase 4 — certificados digitales (hoja CERTIFICADOS P1). El estudio compra paquetes (vigencia de 90 días)
// y cada socio de un SAC-S necesita un certificado. Un certificado validado vence a los 15 días si no se descarga (D16).
const (
	IncCertValidDays       = 15 // vence a los 15 días de validado
	IncCertWarnDays        = 5  // «por vencer»: quedan 5 días o menos
	IncCertPackageWarnDays = 15 // un paquete «por vencer» tiene 15 días o menos de vigencia y cupo sin usar
)

var incCertStatuses = []IncorporationCatalogItem{
	{Key: "pendiente", Label: "Pendiente"}, {Key: "ok", Label: "Validado"}, {Key: "no_realizado", Label: "No realizado"},
}

var incCertStateLabels = map[string]string{
	"pendiente": "Pendiente de validar", "no_realizado": "Validación no realizada", "vigente": "Validado, por descargar",
	"por_vencer": "Por vencer", "vencido": "Vencido sin descargar", "descargado": "Descargado", "anulado": "Anulado",
}

// ─────────────────────────────── Paquetes ───────────────────────────────

type IncorporationCertPackageDTO struct {
	ID        uint   `json:"id"`
	Number    int    `json:"number"`
	StartedAt string `json:"started_at"`
	EndsAt    string `json:"ends_at"`
	ValidDays int    `json:"valid_days"`
	Total     int    `json:"total"`
	Used      int    `json:"used"`
	Remaining int    `json:"remaining"`
	DaysLeft  int    `json:"days_left"` // días de vigencia que le quedan (negativo = vencido)
	State     string `json:"state"`     // vigente | por_vencer | agotado | vencido
	Notes     string `json:"notes"`
}

type IncorporationCertPackagesResult struct {
	Rows       []IncorporationCertPackageDTO `json:"data"`
	Total      int64                         `json:"total"`
	Page       int                           `json:"page"`
	PerPage    int                           `json:"per_page"`
	TotalPages int                           `json:"total_pages"`
}

func certPackageDTO(p models.IncorporationCertPackage, used int, today time.Time) IncorporationCertPackageDTO {
	ends := p.StartedAt.AddDate(0, 0, p.ValidDays)
	left := daysBetween(today, ends)
	d := IncorporationCertPackageDTO{ID: p.ID, Number: p.Number, StartedAt: p.StartedAt.Format(incDateLayout), EndsAt: ends.Format(incDateLayout),
		ValidDays: p.ValidDays, Total: p.Total, Used: used, Remaining: p.Total - used, DaysLeft: left, Notes: p.Notes}
	switch {
	case left < 0:
		d.State = "vencido"
	case d.Remaining <= 0:
		d.State = "agotado"
	case left <= IncCertPackageWarnDays:
		d.State = "por_vencer"
	default:
		d.State = "vigente"
	}
	return d
}

// certUsed cuenta los certificados vigentes (no anulados) de cada paquete.
func certUsed(db *gorm.DB, ids []uint) map[uint]int {
	out := map[uint]int{}
	if len(ids) == 0 {
		return out
	}
	type row struct {
		PackageID uint
		N         int
	}
	var rows []row
	db.Model(&models.IncorporationCertificate{}).Select("package_id, COUNT(*) AS n").Where("package_id IN ? AND voided_at IS NULL", ids).Group("package_id").Scan(&rows)
	for _, r := range rows {
		out[r.PackageID] = r.N
	}
	return out
}

func (s *IncorporationService) ListCertPackages(page, perPage int) (*IncorporationCertPackagesResult, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 25
	}
	today := todayLima()
	q := database.DB.Model(&models.IncorporationCertPackage{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	var ps []models.IncorporationCertPackage
	if err := q.Order("number DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&ps).Error; err != nil {
		return nil, err
	}
	ids := make([]uint, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	used := certUsed(database.DB, ids)
	rows := make([]IncorporationCertPackageDTO, 0, len(ps))
	for _, p := range ps {
		rows = append(rows, certPackageDTO(p, used[p.ID], today))
	}
	pages := int((total + int64(perPage) - 1) / int64(perPage))
	return &IncorporationCertPackagesResult{Rows: rows, Total: total, Page: page, PerPage: perPage, TotalPages: pages}, nil
}

type IncorporationCertPackageInput struct {
	Number    int    `json:"number"` // 0 = el siguiente
	StartedAt string `json:"started_at"`
	ValidDays int    `json:"valid_days"`
	Total     int    `json:"total"`
	Notes     string `json:"notes"`
}

// SaveCertPackage crea (id = 0) o edita un paquete. Al editar, el total no puede quedar por debajo de lo ya usado.
func (s *IncorporationService) SaveCertPackage(id uint, in IncorporationCertPackageInput, userID uint) (*IncorporationCertPackageDTO, error) {
	notes, err := incTrim(in.Notes, 255, "La nota")
	if err != nil {
		return nil, err
	}
	if in.Total < 1 || in.Total > 1000 {
		return nil, errors.New("El total de certificados debe estar entre 1 y 1 000")
	}
	if in.ValidDays == 0 {
		in.ValidDays = 90
	}
	if in.ValidDays < 1 || in.ValidDays > 365 {
		return nil, errors.New("La vigencia debe estar entre 1 y 365 días")
	}
	started, err := parseIncDate(in.StartedAt)
	if err != nil {
		return nil, errors.New("Escriba la fecha de compra del paquete")
	}
	if started.After(todayLima()) {
		return nil, errors.New("La fecha de compra no puede ser futura")
	}
	var out models.IncorporationCertPackage
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if id == 0 {
			number := in.Number
			if number == 0 {
				var max int
				tx.Model(&models.IncorporationCertPackage{}).Select("COALESCE(MAX(number), 0)").Scan(&max)
				number = max + 1
			}
			if number < 1 {
				return errors.New("El número de paquete no es válido")
			}
			var n int64
			tx.Model(&models.IncorporationCertPackage{}).Where("number = ?", number).Count(&n)
			if n > 0 {
				return fmt.Errorf("Ya existe el paquete %d", number)
			}
			out = models.IncorporationCertPackage{Number: number, StartedAt: started, ValidDays: in.ValidDays, Total: in.Total, Notes: notes, CreatedBy: &userID}
			return tx.Create(&out).Error
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&out, id).Error; err != nil {
			return errors.New("Paquete no encontrado")
		}
		if used := certUsed(tx, []uint{id})[id]; in.Total < used {
			return fmt.Errorf("El paquete ya tiene %d certificados: el total no puede ser menor", used)
		}
		out.StartedAt, out.ValidDays, out.Total, out.Notes = started, in.ValidDays, in.Total, notes
		return tx.Save(&out).Error
	})
	if err != nil {
		return nil, err
	}
	d := certPackageDTO(out, certUsed(database.DB, []uint{out.ID})[out.ID], todayLima())
	return &d, nil
}

// ─────────────────────────────── Certificados ───────────────────────────────

type IncorporationCertDTO struct {
	ID            uint    `json:"id"`
	PackageID     uint    `json:"package_id"`
	PackageNumber int     `json:"package_number"`
	FileID        uint    `json:"file_id"`
	FileCode      string  `json:"file_code"`
	BusinessName  string  `json:"business_name"`
	PartnerID     *uint   `json:"partner_id,omitempty"`
	PartnerName   string  `json:"partner_name,omitempty"`
	OrderNumber   string  `json:"order_number"`
	RequestedAt   string  `json:"requested_at"`
	Status        string  `json:"status"`
	ValidatedAt   string  `json:"validated_at,omitempty"`
	ExpiresAt     string  `json:"expires_at,omitempty"`
	DaysLeft      *int    `json:"days_left,omitempty"` // hasta el vencimiento (solo validados sin descargar)
	Downloaded    bool    `json:"downloaded"`
	Extra         bool    `json:"extra"`
	Notes         string  `json:"notes"`
	State         string  `json:"state"`
	StateLabel    string  `json:"state_label"`
	CreatedBy     string  `json:"created_by"`
	VoidedAt      *string `json:"voided_at,omitempty"`
	VoidReason    string  `json:"void_reason,omitempty"`
}

func certState(c models.IncorporationCertificate, today time.Time) (state string, expires string, left *int) {
	if c.ValidatedAt != nil {
		exp := c.ValidatedAt.AddDate(0, 0, IncCertValidDays)
		expires = exp.Format(incDateLayout)
		if !c.Downloaded && c.VoidedAt == nil {
			n := daysBetween(today, exp)
			left = &n
		}
	}
	switch {
	case c.VoidedAt != nil:
		state, left = "anulado", nil
	case c.Downloaded:
		state = "descargado"
	case c.Status == "no_realizado":
		state = "no_realizado"
	case c.Status != "ok" || left == nil:
		state = "pendiente"
	case *left < 0:
		state = "vencido"
	case *left <= IncCertWarnDays:
		state = "por_vencer"
	default:
		state = "vigente"
	}
	return
}

// certDTOs arma las filas con una consulta por tabla (paquete, expediente, socio, usuario).
func (s *IncorporationService) certDTOs(cs []models.IncorporationCertificate) []IncorporationCertDTO {
	today := todayLima()
	pkgIDs, fileIDs, partnerIDs := map[uint]bool{}, map[uint]bool{}, map[uint]bool{}
	uids := map[uint]bool{}
	for _, c := range cs {
		pkgIDs[c.PackageID], fileIDs[c.FileID] = true, true
		if c.PartnerID != nil {
			partnerIDs[*c.PartnerID] = true
		}
		if c.CreatedBy != nil {
			uids[*c.CreatedBy] = true
		}
	}
	keys := func(m map[uint]bool) []uint {
		r := make([]uint, 0, len(m))
		for k := range m {
			r = append(r, k)
		}
		return r
	}
	pkgNum := map[uint]int{}
	if len(pkgIDs) > 0 {
		var ps []models.IncorporationCertPackage
		database.DB.Select("id, number").Where("id IN ?", keys(pkgIDs)).Find(&ps)
		for _, p := range ps {
			pkgNum[p.ID] = p.Number
		}
	}
	type fileInfo struct {
		code, name string
	}
	files := map[uint]fileInfo{}
	if len(fileIDs) > 0 {
		var fs []models.IncorporationFile
		database.DB.Select("id, plan_id, number, business_name").Where("id IN ?", keys(fileIDs)).Find(&fs)
		var plans []models.IncorporationPlan
		database.DB.Select("id, code").Find(&plans)
		codes := map[uint]string{}
		for _, p := range plans {
			codes[p.ID] = p.Code
		}
		for _, f := range fs {
			files[f.ID] = fileInfo{fmt.Sprintf("%s-%d", codes[f.PlanID], f.Number), f.BusinessName}
		}
	}
	partners := map[uint]string{}
	if len(partnerIDs) > 0 {
		var ps []models.IncorporationPartner
		database.DB.Select("id, name").Where("id IN ?", keys(partnerIDs)).Find(&ps)
		for _, p := range ps {
			partners[p.ID] = p.Name
		}
	}
	names := userNames(database.DB, uids)
	out := make([]IncorporationCertDTO, 0, len(cs))
	for _, c := range cs {
		state, expires, left := certState(c, today)
		d := IncorporationCertDTO{ID: c.ID, PackageID: c.PackageID, PackageNumber: pkgNum[c.PackageID], FileID: c.FileID, FileCode: files[c.FileID].code,
			BusinessName: files[c.FileID].name, PartnerID: c.PartnerID, OrderNumber: c.OrderNumber, RequestedAt: c.RequestedAt.Format(incDateLayout),
			Status: c.Status, ExpiresAt: expires, DaysLeft: left, Downloaded: c.Downloaded, Extra: c.Extra, Notes: c.Notes, State: state,
			StateLabel: incCertStateLabels[state], VoidReason: c.VoidReason}
		if c.PartnerID != nil {
			d.PartnerName = partners[*c.PartnerID]
		}
		if c.ValidatedAt != nil {
			d.ValidatedAt = c.ValidatedAt.Format(incDateLayout)
		}
		if c.CreatedBy != nil {
			d.CreatedBy = names[*c.CreatedBy]
		}
		if c.VoidedAt != nil {
			v := c.VoidedAt.Format(incDateLayout)
			d.VoidedAt = &v
		}
		out = append(out, d)
	}
	return out
}

type IncorporationCertParams struct {
	PackageID uint
	State     string // "" = todos los no anulados
	Q         string
	Page      int
	PerPage   int
}

type IncorporationCertsResult struct {
	Rows       []IncorporationCertDTO `json:"data"`
	Total      int64                  `json:"total"`
	Page       int                    `json:"page"`
	PerPage    int                    `json:"per_page"`
	TotalPages int                    `json:"total_pages"`
}

// certStateWhere traduce un estado calculado a su condición SQL (hoy = día de Lima).
func certStateWhere(q *gorm.DB, state string, today time.Time) (*gorm.DB, error) {
	activeUndownloaded := "c.voided_at IS NULL AND c.downloaded = 0"
	switch state {
	case "":
		return q.Where("c.voided_at IS NULL"), nil
	case "anulado":
		return q.Where("c.voided_at IS NOT NULL"), nil
	case "descargado":
		return q.Where("c.voided_at IS NULL AND c.downloaded = 1"), nil
	case "no_realizado":
		return q.Where(activeUndownloaded + " AND c.status = 'no_realizado'"), nil
	case "pendiente":
		return q.Where(activeUndownloaded + " AND c.status = 'pendiente'"), nil
	case "vencido": // validated_at + 15 < hoy
		return q.Where(activeUndownloaded+" AND c.status = 'ok' AND c.validated_at < ?", today.AddDate(0, 0, -IncCertValidDays)), nil
	case "por_vencer": // quedan entre 0 y 5 días
		return q.Where(activeUndownloaded+" AND c.status = 'ok' AND c.validated_at >= ? AND c.validated_at <= ?",
			today.AddDate(0, 0, -IncCertValidDays), today.AddDate(0, 0, -(IncCertValidDays-IncCertWarnDays))), nil
	case "vigente":
		return q.Where(activeUndownloaded+" AND c.status = 'ok' AND c.validated_at > ?", today.AddDate(0, 0, -(IncCertValidDays-IncCertWarnDays))), nil
	}
	return nil, errors.New("Estado no válido")
}

func (s *IncorporationService) ListCertificates(p IncorporationCertParams) (*IncorporationCertsResult, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 || p.PerPage > 100 {
		p.PerPage = 25
	}
	today := todayLima()
	q := database.DB.Table("incorporation_certificates AS c").Joins("JOIN incorporation_files f ON f.id = c.file_id")
	q, err := certStateWhere(q, p.State, today)
	if err != nil {
		return nil, err
	}
	if p.PackageID > 0 {
		q = q.Where("c.package_id = ?", p.PackageID)
	}
	if t := strings.TrimSpace(p.Q); t != "" {
		like := "%" + escapeLike(t) + "%"
		q = q.Where("c.order_number LIKE ? OR f.business_name LIKE ? OR CAST(f.number AS CHAR) LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	var cs []models.IncorporationCertificate
	// Los que vencen antes, primero; los sin fecha de validación al final.
	if err := q.Select("c.*").Order("(c.validated_at IS NULL) ASC, c.validated_at ASC, c.id ASC").Offset((p.Page - 1) * p.PerPage).Limit(p.PerPage).Scan(&cs).Error; err != nil {
		return nil, err
	}
	pages := int((total + int64(p.PerPage) - 1) / int64(p.PerPage))
	return &IncorporationCertsResult{Rows: s.certDTOs(cs), Total: total, Page: p.Page, PerPage: p.PerPage, TotalPages: pages}, nil
}

type IncorporationCertAlertsDTO struct {
	Expiring         int64 `json:"expiring"`          // certificados por vencer
	Expired          int64 `json:"expired"`           // vencidos sin descargar
	Pending          int64 `json:"pending"`           // sin validar
	PackagesExpiring int64 `json:"packages_expiring"` // paquetes por vencer con cupo
	Available        int64 `json:"available"`         // cupos libres en paquetes no vencidos
}

func (s *IncorporationService) CertAlerts() (*IncorporationCertAlertsDTO, error) {
	today := todayLima()
	count := func(state string) int64 {
		q := database.DB.Table("incorporation_certificates AS c")
		q, _ = certStateWhere(q, state, today)
		var n int64
		q.Count(&n)
		return n
	}
	out := &IncorporationCertAlertsDTO{Expiring: count("por_vencer"), Expired: count("vencido"), Pending: count("pendiente")}
	var ps []models.IncorporationCertPackage
	if err := database.DB.Find(&ps).Error; err != nil {
		return nil, err
	}
	ids := make([]uint, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	used := certUsed(database.DB, ids)
	for _, p := range ps {
		d := certPackageDTO(p, used[p.ID], today)
		if d.State == "por_vencer" {
			out.PackagesExpiring++
		}
		if d.State != "vencido" && d.Remaining > 0 {
			out.Available += int64(d.Remaining)
		}
	}
	return out, nil
}

// ─────────────────────────────── Certificados de un expediente ───────────────────────────────

type IncorporationFileCertsDTO struct {
	Enabled      bool                          `json:"enabled"` // solo los expedientes de sociedad SAC-S usan certificados
	Certificates []IncorporationCertDTO        `json:"certificates"`
	Partners     []IncorporationCertPartnerDTO `json:"partners"`
	Packages     []IncorporationCertPackageDTO `json:"packages"` // con cupo y no vencidos: de dónde se puede tomar uno
	Statuses     []IncorporationCatalogItem    `json:"statuses"`
}

type IncorporationCertPartnerDTO struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

func (s *IncorporationService) FileCertificates(fileID uint) (*IncorporationFileCertsDTO, error) {
	var f models.IncorporationFile
	if err := database.DB.First(&f, fileID).Error; err != nil {
		return nil, errors.New("Expediente no encontrado")
	}
	out := &IncorporationFileCertsDTO{Enabled: f.SocietyType == "SACS", Certificates: []IncorporationCertDTO{}, Partners: []IncorporationCertPartnerDTO{},
		Packages: []IncorporationCertPackageDTO{}, Statuses: incCertStatuses}
	var cs []models.IncorporationCertificate
	if err := database.DB.Where("file_id = ?", fileID).Order("id ASC").Find(&cs).Error; err != nil {
		return nil, err
	}
	out.Certificates = s.certDTOs(cs)
	var ps []models.IncorporationPartner
	database.DB.Where("file_id = ? AND removed_at IS NULL", fileID).Order("sort ASC, id ASC").Find(&ps)
	for _, p := range ps {
		out.Partners = append(out.Partners, IncorporationCertPartnerDTO{ID: p.ID, Name: p.Name})
	}
	if out.Enabled {
		// Los 100 paquetes más recientes bastan: el estudio compra uno cada pocas semanas y cada uno vence a los 90 días.
		all, err := s.ListCertPackages(1, 100)
		if err != nil {
			return nil, err
		}
		for _, p := range all.Rows {
			if p.Remaining > 0 && p.State != "vencido" {
				out.Packages = append(out.Packages, p)
			}
		}
	}
	return out, nil
}

type IncorporationCertInput struct {
	PackageID   uint   `json:"package_id"`
	PartnerID   *uint  `json:"partner_id"`
	OrderNumber string `json:"order_number"`
	RequestedAt string `json:"requested_at"`
	Status      string `json:"status"`
	ValidatedAt string `json:"validated_at"`
	Downloaded  bool   `json:"downloaded"`
	Extra       bool   `json:"extra"`
	Notes       string `json:"notes"`
}

// SaveCertificate registra (id = 0) o corrige un certificado del expediente. Valida el cupo y la vigencia del paquete, la coherencia
// de las fechas y que el n.º de pedido no esté repetido en otro certificado vigente.
func (s *IncorporationService) SaveCertificate(fileID, id uint, in IncorporationCertInput, userID uint) error {
	order, err := incTrim(in.OrderNumber, 30, "El n.º de pedido")
	if err != nil {
		return err
	}
	notes, err := incTrim(in.Notes, 255, "La nota")
	if err != nil {
		return err
	}
	if !catalogHas(incCertStatuses, in.Status) {
		return errors.New("Elija el estado de la validación")
	}
	today := todayLima()
	requested := today
	if strings.TrimSpace(in.RequestedAt) != "" {
		if requested, err = parseIncDate(in.RequestedAt); err != nil {
			return err
		}
	}
	if requested.After(today) {
		return errors.New("La fecha de solicitud no puede ser futura")
	}
	var validated *time.Time
	if strings.TrimSpace(in.ValidatedAt) != "" {
		v, err := parseIncDate(in.ValidatedAt)
		if err != nil {
			return err
		}
		if v.After(today) {
			return errors.New("La fecha de validación no puede ser futura")
		}
		if v.Before(requested) {
			return errors.New("La validación no puede ser anterior a la solicitud")
		}
		validated = &v
	}
	if in.Status == "ok" && validated == nil {
		return errors.New("Un certificado validado necesita su fecha de validación")
	}
	if in.Status != "ok" {
		validated = nil
	}
	if in.Downloaded && in.Status != "ok" {
		return errors.New("Solo se puede marcar como descargado un certificado validado")
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		if f.SocietyType != "SACS" {
			return errors.New("Los certificados digitales son para sociedades SAC-S")
		}
		var pkg models.IncorporationCertPackage
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&pkg, in.PackageID).Error; err != nil {
			return errors.New("Elija el paquete de certificados")
		}
		if requested.Before(pkg.StartedAt) {
			return fmt.Errorf("La solicitud es anterior a la compra del paquete %d (%s)", pkg.Number, pkg.StartedAt.Format("02/01/2006"))
		}
		if ends := pkg.StartedAt.AddDate(0, 0, pkg.ValidDays); requested.After(ends) {
			return fmt.Errorf("El paquete %d venció el %s", pkg.Number, ends.Format("02/01/2006"))
		}
		if in.PartnerID != nil {
			var n int64
			tx.Model(&models.IncorporationPartner{}).Where("id = ? AND file_id = ? AND removed_at IS NULL", *in.PartnerID, fileID).Count(&n)
			if n == 0 {
				return errors.New("El socio no pertenece a este expediente")
			}
		}
		if order != "" {
			var other models.IncorporationCertificate
			dup := tx.Where("order_number = ? AND voided_at IS NULL AND id <> ?", order, id).First(&other)
			if dup.Error == nil {
				return fmt.Errorf("El pedido %s ya está registrado en otro certificado", order)
			}
		}
		var cert models.IncorporationCertificate
		label := "Certificado nuevo"
		if id == 0 {
			if used := certUsed(tx, []uint{pkg.ID})[pkg.ID]; used >= pkg.Total {
				return fmt.Errorf("El paquete %d no tiene certificados disponibles", pkg.Number)
			}
			cert = models.IncorporationCertificate{FileID: fileID, CreatedBy: &userID}
		} else {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND file_id = ?", id, fileID).First(&cert).Error; err != nil {
				return errors.New("Certificado no encontrado")
			}
			if cert.VoidedAt != nil {
				return errors.New("El certificado está anulado")
			}
			if cert.PackageID != pkg.ID {
				if used := certUsed(tx, []uint{pkg.ID})[pkg.ID]; used >= pkg.Total {
					return fmt.Errorf("El paquete %d no tiene certificados disponibles", pkg.Number)
				}
			}
			label = "Certificado actualizado"
		}
		wasExtra := cert.Extra
		cert.PackageID, cert.PartnerID, cert.OrderNumber, cert.RequestedAt = pkg.ID, in.PartnerID, order, requested
		cert.Status, cert.ValidatedAt, cert.Downloaded, cert.Extra, cert.Notes = in.Status, validated, in.Downloaded, in.Extra, notes
		if err := tx.Save(&cert).Error; err != nil {
			return err
		}
		state, _, _ := certState(cert, today)
		if err := incAudit(tx, f.ID, userID, "certificate", "", fmt.Sprintf("%s: paquete %d · pedido %s · %s", label, pkg.Number, orDash(order), strings.ToLower(incCertStateLabels[state]))); err != nil {
			return err
		}
		switch {
		case cert.Extra && !wasExtra:
			return addCertExtraCharge(tx, f, cert.ID, userID)
		case !cert.Extra && wasExtra:
			return voidCertExtraCharge(tx, f, cert.ID, "El certificado ya no es adicional", userID)
		}
		return nil
	})
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// VoidCertificate anula un certificado (pedido duplicado, revocado u observado): libera el cupo del paquete y queda en el historial.
func (s *IncorporationService) VoidCertificate(fileID, id uint, reason string, userID uint) error {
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
		var c models.IncorporationCertificate
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND file_id = ?", id, fileID).First(&c).Error; err != nil {
			return errors.New("Certificado no encontrado")
		}
		if c.VoidedAt != nil {
			return errors.New("El certificado ya está anulado")
		}
		now := time.Now()
		c.VoidedAt, c.VoidedBy, c.VoidReason = &now, &userID, reason
		if err := tx.Save(&c).Error; err != nil {
			return err
		}
		if c.Extra {
			if err := voidCertExtraCharge(tx, f, c.ID, "Certificado anulado: "+reason, userID); err != nil {
				return err
			}
		}
		return incAudit(tx, f.ID, userID, "certificate_void", orDash(c.OrderNumber), "Anulado: "+reason)
	})
}

const (
	incCertExtraConcept = "certificado_adicional"
	incCertExtraPrice   = 50.0
)

// certExtraPrice precio vigente del certificado adicional (editable en Tarifario; S/ 50 de fábrica).
func certExtraPrice(tx *gorm.DB) float64 {
	if v, ok := incPriceOverridesDB(tx, "charge")[incCertExtraConcept]; ok && v > 0 {
		return v
	}
	return incCertExtraPrice
}

// addCertExtraCharge carga al cliente el certificado adicional (S/ 50). Si el expediente ya está cerrado no se le pueden sumar cargos:
// queda anotado en el historial para registrarlo a mano.
func addCertExtraCharge(tx *gorm.DB, f *models.IncorporationFile, certID, userID uint) error {
	var n int64
	tx.Model(&models.IncorporationCharge{}).Where("certificate_id = ? AND voided_at IS NULL", certID).Count(&n)
	if n > 0 {
		return nil
	}
	if f.Status != models.IncorporationStatusEnCurso {
		return incAudit(tx, f.ID, userID, "charge", "", "Certificado adicional: el expediente está cerrado, registre el cargo de "+money(certExtraPrice(tx))+" a mano")
	}
	c := models.IncorporationCharge{FileID: f.ID, Concept: incCertExtraConcept, Amount: certExtraPrice(tx), Reason: "Certificado digital adicional", ChargedAt: todayLima(), CertificateID: &certID, CreatedBy: &userID}
	if err := tx.Create(&c).Error; err != nil {
		return err
	}
	return incAudit(tx, f.ID, userID, "charge", "", fmt.Sprintf("%s · %s", catalogLabel(incChargeConcepts, c.Concept), money(c.Amount)))
}

// voidCertExtraCharge anula el cargo del certificado adicional (si lo hay y no está anulado).
func voidCertExtraCharge(tx *gorm.DB, f *models.IncorporationFile, certID uint, reason string, userID uint) error {
	var c models.IncorporationCharge
	if err := tx.Where("certificate_id = ? AND voided_at IS NULL", certID).First(&c).Error; err != nil {
		return nil
	}
	t := liveTotals(tx, f)
	if t.Paid > t.Total-c.Amount+incMoneyTol {
		return errors.New("El cargo del certificado adicional ya está cobrado: anule antes el cobro que corresponda")
	}
	if err := tx.Model(&c).Updates(map[string]interface{}{"voided_at": time.Now(), "voided_by": userID, "void_reason": reason}).Error; err != nil {
		return err
	}
	return incAudit(tx, f.ID, userID, "charge_void", catalogLabel(incChargeConcepts, c.Concept)+" · "+money(c.Amount), "Anulado: "+reason)
}
