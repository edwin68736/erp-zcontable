package services

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"
	debtsvc "miappfiber/services/debt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Dinero de Constitución de empresas (fase 2): cobros, cargos adicionales, egresos, devoluciones, tarifario/cotizador y cobranzas.
// Reglas (docs/constitucion-empresas-analisis-y-diseno-2026-12-29.md, D5–D11): precio = costo base del tarifario + cargos adicionales;
// el estado de cobro se CALCULA (no se escribe); nada se borra, se anula con motivo; las devoluciones las aprueba un supervisor;
// no se termina un expediente sin confirmar sus egresos.

const (
	incMoneyTol     = 0.005
	incMaxAmount    = 9999999.0
	incMinRetention = 50.0 // D8: retención mínima al abandonar
)

func money(v float64) string { return fmt.Sprintf("S/ %.2f", v) }

// ─────────────────────────────── Catálogos cerrados (D18) ───────────────────────────────

type IncorporationCatalogItem struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Amount float64 `json:"amount"` // monto sugerido (0 = sin sugerencia)
}

var (
	incMethods = []IncorporationCatalogItem{{Key: "yape", Label: "Yape"}, {Key: "transferencia", Label: "Transferencia"}, {Key: "efectivo", Label: "Efectivo"}}
	// Certificado digital adicional: se le cobra al cliente (S/ 50) y el cargo nace solo al marcar el certificado como adicional.
	// Formas de cobro: las tres de dinero y «a cuenta de contabilidad» (D12), que no entra dinero: crea una deuda en la empresa del ERP.
	incMethodAccount  = "cuenta"
	incPaymentMethods = append(append([]IncorporationCatalogItem{}, incMethods...), IncorporationCatalogItem{Key: incMethodAccount, Label: "A cuenta de contabilidad"})
	incVouchers       = []IncorporationCatalogItem{
		{Key: "nota_venta", Label: "Nota de venta"}, {Key: "ticket", Label: "Ticket"}, {Key: "boleta", Label: "Boleta"}, {Key: "factura", Label: "Factura"},
	}
	// Cargos adicionales y su monto sugerido (D7).
	incChargeConcepts = []IncorporationCatalogItem{
		{Key: "socio_adicional", Label: "Socio adicional", Amount: 50},
		{Key: "cargo_adicional", Label: "Cargo de subgerente / cargo adicional", Amount: 50},
		{Key: "nueva_reserva", Label: "Nueva reserva de nombre", Amount: 30},
		{Key: "nueva_documentacion", Label: "Nueva documentación / documentos modificados", Amount: 30},
		{Key: "link_validacion", Label: "Link de validación nuevo", Amount: 25},
		{Key: "validacion_conyuge", Label: "Validación del cónyuge", Amount: 50},
		{Key: "minuta_modificada", Label: "Modificación de minuta", Amount: 50},
		{Key: "separacion_patrimonios", Label: "Partida de separación de patrimonios", Amount: 10},
		{Key: "firma_digital", Label: "Firma digital", Amount: 100},
		{Key: incCertExtraConcept, Label: "Certificado digital adicional", Amount: incCertExtraPrice},
		{Key: "derechos_notariales", Label: "Derechos notariales (al costo)"},
		{Key: "derechos_registrales", Label: "Derechos registrales (al costo)"},
		{Key: "redaccion_acta", Label: "Redacción de acta", Amount: 50},
		{Key: "otro", Label: "Otro (explique el motivo)"},
	}
	incExpenseConcepts = []IncorporationCatalogItem{
		{Key: "reserva_nombre", Label: "Reserva de nombre"}, {Key: "derechos_notariales", Label: "Derechos notariales"},
		{Key: "testimonio", Label: "Testimonio"}, {Key: "certificado_digital", Label: "Certificado digital"},
		{Key: "derechos_registrales", Label: "Derechos registrales"}, {Key: "abogado", Label: "Abogado"}, {Key: "otro", Label: "Otro"},
	}
)

// incStandardExpenses costos estándar que se precargan (D10); la persona los confirma o corrige. Salen del Excel del estudio.
func incStandardExpenses(planCode string) []IncorporationCatalogItem {
	return withOverrides(incStandardExpensesBase(planCode), "cost:"+planCode)
}

func incStandardExpensesBase(planCode string) []IncorporationCatalogItem {
	switch planCode {
	case "MF": // modificaciones: los derechos de terceros se cobran aparte, al costo (D5); no hay costo estándar
		return nil
	case "ZA": // SAC-S virtual: sin notaría
		return []IncorporationCatalogItem{{Key: "reserva_nombre", Amount: 18.70}, {Key: "certificado_digital", Amount: 42}}
	case "ZL":
		return []IncorporationCatalogItem{{Key: "reserva_nombre", Amount: 26.40}, {Key: "derechos_notariales", Amount: 200}, {Key: "testimonio", Amount: 50}, {Key: "certificado_digital", Amount: 42}}
	default:
		return []IncorporationCatalogItem{{Key: "reserva_nombre", Amount: 15}, {Key: "derechos_notariales", Amount: 65}, {Key: "testimonio", Amount: 50}, {Key: "certificado_digital", Amount: 42}}
	}
}

func catalogHas(list []IncorporationCatalogItem, key string) bool {
	for _, i := range list {
		if i.Key == key {
			return true
		}
	}
	return false
}

func catalogLabel(list []IncorporationCatalogItem, key string) string {
	for _, i := range list {
		if i.Key == key {
			return i.Label
		}
	}
	return key
}

type IncorporationMoneyCatalogs struct {
	Methods         []IncorporationCatalogItem `json:"methods"`
	PaymentMethods  []IncorporationCatalogItem `json:"payment_methods"`
	Vouchers        []IncorporationCatalogItem `json:"vouchers"`
	ChargeConcepts  []IncorporationCatalogItem `json:"charge_concepts"`
	ExpenseConcepts []IncorporationCatalogItem `json:"expense_concepts"`
	StandardCosts   []IncorporationCatalogItem `json:"standard_costs"` // del plan pedido
}

func (s *IncorporationService) MoneyCatalogs(planCode string) IncorporationMoneyCatalogs {
	return IncorporationMoneyCatalogs{Methods: incMethods, PaymentMethods: incPaymentMethods, Vouchers: incVouchers, ChargeConcepts: incChargeList(), ExpenseConcepts: incExpenseConcepts,
		StandardCosts: incStandardExpenses(strings.ToUpper(strings.TrimSpace(planCode)))}
}

// ─────────────────────────────── Totales ───────────────────────────────

// IncorporationMoneyTotals resumen de dinero de un expediente (va dentro de cada fila de la grilla).
type IncorporationMoneyTotals struct {
	BasePrice         *float64 `json:"base_price"`
	ChargesTotal      float64  `json:"charges_total"` // cargos adicionales vigentes
	Total             float64  `json:"total"`         // costo base + cargos
	Paid              float64  `json:"paid"`          // cobrado (sin anulados)
	Refunded          float64  `json:"refunded"`
	Balance           float64  `json:"balance"`    // por cobrar (0 si el expediente está cerrado)
	PayStatus         string   `json:"pay_status"` // sin_precio | sin_cobro | parcial | cancelado | no_cobrable
	ExpensesConfirmed bool     `json:"expenses_confirmed"`
}

func sumByFile(db *gorm.DB, table string, ids []uint, where string) map[uint]float64 {
	var rows []struct {
		FileID uint
		S      float64
	}
	q := db.Table(table).Select("file_id, COALESCE(SUM(amount),0) AS s").Where("file_id IN ?", ids).Where("voided_at IS NULL")
	if where != "" {
		q = q.Where(where)
	}
	q.Group("file_id").Scan(&rows)
	out := make(map[uint]float64, len(rows))
	for _, r := range rows {
		out[r.FileID] = r.S
	}
	return out
}

func payStatus(status string, base *float64, total, paid float64) string {
	switch {
	case status == models.IncorporationStatusAbandonado || status == models.IncorporationStatusAnulado:
		return "no_cobrable"
	case base == nil || total <= 0:
		return "sin_precio"
	case paid+incMoneyTol >= total:
		return "cancelado"
	case paid > 0:
		return "parcial"
	}
	return "sin_cobro"
}

func totalsFor(f models.IncorporationFile, charges, paid, refunded float64) IncorporationMoneyTotals {
	t := IncorporationMoneyTotals{BasePrice: f.BasePrice, ChargesTotal: round2(charges), Paid: round2(paid), Refunded: round2(refunded), ExpensesConfirmed: f.ExpensesConfirmedAt != nil}
	if f.BasePrice != nil {
		t.Total = round2(*f.BasePrice + charges)
	}
	t.PayStatus = payStatus(f.Status, f.BasePrice, t.Total, paid)
	if t.PayStatus == "sin_cobro" || t.PayStatus == "parcial" {
		t.Balance = round2(t.Total - paid)
	}
	return t
}

// moneyTotals totales de varios expedientes con una consulta por tabla.
func moneyTotals(db *gorm.DB, files []models.IncorporationFile) map[uint]IncorporationMoneyTotals {
	ids := make([]uint, 0, len(files))
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	out := make(map[uint]IncorporationMoneyTotals, len(files))
	if len(ids) == 0 {
		return out
	}
	charges := sumByFile(db, "incorporation_charges", ids, "")
	paid := sumByFile(db, "incorporation_payments", ids, "")
	refunded := refundedByFile(db, ids)
	for _, f := range files {
		out[f.ID] = totalsFor(f, charges[f.ID], paid[f.ID], refunded[f.ID])
	}
	return out
}

func refundedByFile(db *gorm.DB, ids []uint) map[uint]float64 {
	var rows []struct {
		FileID uint
		S      float64
	}
	db.Table("incorporation_refunds").Select("file_id, COALESCE(SUM(amount),0) AS s").Where("file_id IN ? AND status = ?", ids, models.IncorporationRefundAprobada).Group("file_id").Scan(&rows)
	out := make(map[uint]float64, len(rows))
	for _, r := range rows {
		out[r.FileID] = r.S
	}
	return out
}

// ─────────────────────────────── Detalle del dinero de un expediente ───────────────────────────────

type IncorporationPaymentDTO struct {
	ID            uint    `json:"id"`
	Kind          string  `json:"kind"`
	Amount        float64 `json:"amount"`
	PaidAt        string  `json:"paid_at"`
	Method        string  `json:"method"`
	VoucherType   string  `json:"voucher_type"`
	VoucherNumber string  `json:"voucher_number"`
	Notes         string  `json:"notes"`
	UserName      string  `json:"user_name"`
	Voided        bool    `json:"voided"`
	VoidReason    string  `json:"void_reason"`
	// A cuenta de contabilidad (D12): la deuda que se creó en la empresa y cómo va.
	ReceiptLinked   bool    `json:"receipt_linked"` // el comprobante es uno emitido por el ERP
	DocumentID      uint    `json:"document_id,omitempty"`
	DocumentNumber  string  `json:"document_number,omitempty"`
	DocumentStatus  string  `json:"document_status,omitempty"`
	DocumentBalance float64 `json:"document_balance,omitempty"`
}

type IncorporationChargeDTO struct {
	ID         uint    `json:"id"`
	Concept    string  `json:"concept"`
	Label      string  `json:"label"`
	Amount     float64 `json:"amount"`
	Reason     string  `json:"reason"`
	ChargedAt  string  `json:"charged_at"`
	UserName   string  `json:"user_name"`
	Voided     bool    `json:"voided"`
	VoidReason string  `json:"void_reason"`
}

type IncorporationExpenseDTO struct {
	ID         uint    `json:"id"`
	Concept    string  `json:"concept"`
	Label      string  `json:"label"`
	Amount     float64 `json:"amount"`
	PaidAt     string  `json:"paid_at"`
	PaidBy     string  `json:"paid_by"`
	Voucher    string  `json:"voucher"`
	Notes      string  `json:"notes"`
	UserName   string  `json:"user_name"`
	Voided     bool    `json:"voided"`
	VoidReason string  `json:"void_reason"`
}

type IncorporationRefundDTO struct {
	ID           uint    `json:"id"`
	Amount       float64 `json:"amount"`
	Method       string  `json:"method"`
	Reason       string  `json:"reason"`
	Status       string  `json:"status"`
	RequestedBy  string  `json:"requested_by"`
	DecidedBy    string  `json:"decided_by"`
	DecisionNote string  `json:"decision_note"`
	CreatedAt    string  `json:"created_at"`
}

// IncorporationRefundSuggestion D8: retención = mayor entre S/ 50 y lo gastado en terceros; el resto se devuelve.
type IncorporationRefundSuggestion struct {
	Paid      float64 `json:"paid"`
	Spent     float64 `json:"spent"`
	Retention float64 `json:"retention"`
	Refund    float64 `json:"refund"` // lo que aún se puede devolver
}

// IncorporationMarginDTO solo lo ve quien tiene el permiso de finanzas.
type IncorporationMarginDTO struct {
	Income         float64  `json:"income"` // cobrado menos devuelto
	Cost           float64  `json:"cost"`   // egresos pagados por el estudio
	Margin         float64  `json:"margin"`
	MarginPct      *float64 `json:"margin_pct"`      // sobre lo cobrado
	ExpectedMargin float64  `json:"expected_margin"` // total del trámite menos costo
}

type IncorporationMoneyDTO struct {
	IncorporationMoneyTotals
	SuggestedPrice   *float64                       `json:"suggested_price"` // según el tarifario (capital del expediente)
	ThirdPartyCost   float64                        `json:"third_party_cost"`
	OnAccount        float64                        `json:"on_account"`         // cobrado cargándolo a cuenta de contabilidad (D12)
	OnAccountPending float64                        `json:"on_account_pending"` // de eso, lo que Contabilidad todavía no cobra
	Payments         []IncorporationPaymentDTO      `json:"payments"`
	Charges          []IncorporationChargeDTO       `json:"charges"`
	Expenses         []IncorporationExpenseDTO      `json:"expenses"`
	Refunds          []IncorporationRefundDTO       `json:"refunds"`
	RefundSuggestion *IncorporationRefundSuggestion `json:"refund_suggestion,omitempty"`
	Margin           *IncorporationMarginDTO        `json:"margin,omitempty"`
}

func userNames(db *gorm.DB, ids map[uint]bool) map[uint]string {
	out := map[uint]string{}
	if len(ids) == 0 {
		return out
	}
	keys := make([]uint, 0, len(ids))
	for k := range ids {
		keys = append(keys, k)
	}
	var us []models.User
	db.Unscoped().Select("id, name").Where("id IN ?", keys).Find(&us)
	for _, u := range us {
		out[u.ID] = u.Name
	}
	return out
}

func idv(p *uint) uint {
	if p == nil {
		return 0
	}
	return *p
}

func dayStr(t time.Time) string { return t.Format(incDateLayout) }

func (s *IncorporationService) GetMoney(fileID uint, withMargin bool) (*IncorporationMoneyDTO, error) {
	db := database.DB
	f, err := s.loadFile(db, fileID)
	if err != nil {
		return nil, err
	}
	var payments []models.IncorporationPayment
	var charges []models.IncorporationCharge
	var expenses []models.IncorporationExpense
	var refunds []models.IncorporationRefund
	db.Where("file_id = ?", fileID).Order("paid_at, id").Find(&payments)
	db.Where("file_id = ?", fileID).Order("charged_at, id").Find(&charges)
	db.Where("file_id = ?", fileID).Order("id").Find(&expenses)
	db.Where("file_id = ?", fileID).Order("id").Find(&refunds)

	uids := map[uint]bool{}
	var paid, chg, spent, refundedOK, refundedAny float64
	for _, p := range payments {
		uids[idv(p.CreatedBy)] = true
		if p.VoidedAt == nil {
			paid += p.Amount
		}
	}
	for _, c := range charges {
		uids[idv(c.CreatedBy)] = true
		if c.VoidedAt == nil {
			chg += c.Amount
		}
	}
	for _, e := range expenses {
		uids[idv(e.CreatedBy)] = true
		if e.VoidedAt == nil && e.PaidBy == "estudio" {
			spent += e.Amount
		}
	}
	for _, r := range refunds {
		uids[idv(r.RequestedBy)], uids[idv(r.DecidedBy)] = true, true
		if r.Status == models.IncorporationRefundAprobada {
			refundedOK += r.Amount
		}
		if r.Status != models.IncorporationRefundRechazada {
			refundedAny += r.Amount
		}
	}
	names := userNames(db, uids)

	out := &IncorporationMoneyDTO{IncorporationMoneyTotals: totalsFor(*f, chg, paid, refundedOK), ThirdPartyCost: round2(spent),
		Payments: []IncorporationPaymentDTO{}, Charges: []IncorporationChargeDTO{}, Expenses: []IncorporationExpenseDTO{}, Refunds: []IncorporationRefundDTO{}}
	docs := accountDocs(db, payments)
	for _, p := range payments {
		d := IncorporationPaymentDTO{ID: p.ID, Kind: p.Kind, Amount: p.Amount, PaidAt: dayStr(p.PaidAt), Method: p.Method,
			VoucherType: p.VoucherType, VoucherNumber: p.VoucherNumber, Notes: p.Notes, UserName: names[idv(p.CreatedBy)], Voided: p.VoidedAt != nil, VoidReason: p.VoidReason}
		d.ReceiptLinked = p.ReceiptID != nil
		if p.DocumentID != nil {
			if doc, ok := docs[*p.DocumentID]; ok {
				d.DocumentID, d.DocumentNumber, d.DocumentStatus, d.DocumentBalance = doc.ID, doc.Number, doc.Status, doc.BalanceAmount
				if p.VoidedAt == nil {
					out.OnAccount += p.Amount
					out.OnAccountPending += math.Max(doc.BalanceAmount, 0)
				}
			}
		}
		out.Payments = append(out.Payments, d)
	}
	out.OnAccount, out.OnAccountPending = round2(out.OnAccount), round2(out.OnAccountPending)
	for _, c := range charges {
		out.Charges = append(out.Charges, IncorporationChargeDTO{ID: c.ID, Concept: c.Concept, Label: catalogLabel(incChargeConcepts, c.Concept), Amount: c.Amount,
			Reason: c.Reason, ChargedAt: dayStr(c.ChargedAt), UserName: names[idv(c.CreatedBy)], Voided: c.VoidedAt != nil, VoidReason: c.VoidReason})
	}
	for _, e := range expenses {
		d := IncorporationExpenseDTO{ID: e.ID, Concept: e.Concept, Label: catalogLabel(incExpenseConcepts, e.Concept), Amount: e.Amount, PaidBy: e.PaidBy,
			Voucher: e.Voucher, Notes: e.Notes, UserName: names[idv(e.CreatedBy)], Voided: e.VoidedAt != nil, VoidReason: e.VoidReason}
		if e.PaidAt != nil {
			d.PaidAt = dayStr(*e.PaidAt)
		}
		out.Expenses = append(out.Expenses, d)
	}
	for _, r := range refunds {
		out.Refunds = append(out.Refunds, IncorporationRefundDTO{ID: r.ID, Amount: r.Amount, Method: r.Method, Reason: r.Reason, Status: r.Status,
			RequestedBy: names[idv(r.RequestedBy)], DecidedBy: names[idv(r.DecidedBy)], DecisionNote: r.DecisionNote, CreatedAt: r.CreatedAt.Format(time.RFC3339)})
	}
	if f.Status == models.IncorporationStatusAbandonado || f.Status == models.IncorporationStatusAnulado {
		ret := math.Min(paid, math.Max(incMinRetention, spent))
		out.RefundSuggestion = &IncorporationRefundSuggestion{Paid: round2(paid), Spent: round2(spent), Retention: round2(ret), Refund: round2(math.Max(paid-ret-refundedAny, 0))}
	}
	if f.Capital != nil && f.Status != models.IncorporationStatusAnulado {
		if plan, err := s.planByID(f.PlanID); err == nil {
			if q, err := s.Quote(plan.Code, *f.Capital, 0, false); err == nil && q != nil {
				v := q.Total
				out.SuggestedPrice = &v
			}
		}
	}
	if withMargin {
		m := &IncorporationMarginDTO{Income: round2(paid - refundedOK), Cost: round2(spent)}
		m.Margin = round2(m.Income - m.Cost)
		if m.Income > 0 {
			p := round2(m.Margin / m.Income * 100)
			m.MarginPct = &p
		}
		m.ExpectedMargin = round2(out.Total - spent)
		out.Margin = m
	}
	return out, nil
}

func (s *IncorporationService) planByID(id uint) (*models.IncorporationPlan, error) {
	var p models.IncorporationPlan
	if err := database.DB.First(&p, id).Error; err != nil {
		return nil, errors.New("Plan no encontrado")
	}
	return &p, nil
}

// ─────────────────────────────── Tarifario y cotizador ───────────────────────────────

type IncorporationQuoteLine struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
}

type IncorporationQuoteDTO struct {
	PlanCode string                   `json:"plan_code"`
	Lines    []IncorporationQuoteLine `json:"lines"`
	Total    float64                  `json:"total"`
	Advance  float64                  `json:"advance"` // adelanto sugerido (50 %)
}

// Quote cotiza según el tarifario del plan: precio del tramo de capital (o el de cláusulas/facultades) + socios adicionales (más de 3).
// Devuelve nil si el plan no tiene tarifario o el capital supera el último tramo (se cotiza a mano).
func (s *IncorporationService) Quote(planCode string, capital float64, partners int, clauses bool) (*IncorporationQuoteDTO, error) {
	plan, err := s.planByCode(planCode)
	if err != nil {
		return nil, err
	}
	if capital <= 0 {
		return nil, errors.New("El monto de capital debe ser un número mayor que cero")
	}
	var tier models.IncorporationPriceTier
	if err := database.DB.Where("plan_id = ? AND capital_to >= ?", plan.ID, capital).Order("capital_to ASC").First(&tier).Error; err != nil {
		return nil, nil
	}
	price, label := tier.Price, "Constitución según tarifario"
	if clauses && tier.ClausesPrice != nil {
		price, label = *tier.ClausesPrice, "Constitución con cláusulas o facultades especiales"
	}
	q := &IncorporationQuoteDTO{PlanCode: plan.Code, Lines: []IncorporationQuoteLine{{Label: label, Amount: price}}}
	total := price
	if partners > 3 {
		extra := float64(partners-3) * 50
		q.Lines = append(q.Lines, IncorporationQuoteLine{Label: fmt.Sprintf("%d socios adicionales (más de 3)", partners-3), Amount: extra})
		total += extra
	}
	q.Total = round2(total)
	q.Advance = round2(math.Round(q.Total / 2))
	return q, nil
}

// ─────────────────────────────── Operaciones ───────────────────────────────

func incAudit(tx *gorm.DB, fileID, userID uint, field, old, nw string) error {
	return tx.Create(&models.IncorporationAudit{FileID: fileID, UserID: &userID, Field: field, OldValue: old, NewValue: nw}).Error
}

func lockOpenFile(tx *gorm.DB, id uint, needOpen bool) (*models.IncorporationFile, error) {
	var f models.IncorporationFile
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&f, id).Error; err != nil {
		return nil, errors.New("Expediente no encontrado")
	}
	if f.Status == models.IncorporationStatusAnulado {
		return nil, errors.New("El expediente está anulado")
	}
	if needOpen && f.Status == models.IncorporationStatusAbandonado {
		return nil, errors.New("El expediente está abandonado: ya no admite cobros ni cargos (solo devoluciones)")
	}
	return &f, nil
}

func liveTotals(tx *gorm.DB, f *models.IncorporationFile) IncorporationMoneyTotals {
	ids := []uint{f.ID}
	return totalsFor(*f, sumByFile(tx, "incorporation_charges", ids, "")[f.ID], sumByFile(tx, "incorporation_payments", ids, "")[f.ID], refundedByFile(tx, ids)[f.ID])
}

func checkAmount(v float64, allowZero bool) error {
	if math.IsNaN(v) || v < 0 || (!allowZero && v <= 0) || v > incMaxAmount {
		return errors.New("El monto debe ser un número mayor que cero")
	}
	return nil
}

func optDate(v string, what string) (*time.Time, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	t, err := parseIncDate(v)
	if err != nil {
		return nil, err
	}
	if t.After(todayLima()) {
		return nil, fmt.Errorf("La fecha %s no puede ser futura", what)
	}
	return &t, nil
}

type IncorporationPaymentInput struct {
	Kind          string  `json:"kind"`
	Amount        float64 `json:"amount"`
	PaidAt        string  `json:"paid_at"`
	Method        string  `json:"method"`
	VoucherType   string  `json:"voucher_type"`
	VoucherNumber string  `json:"voucher_number"`
	Notes         string  `json:"notes"`
}

func (s *IncorporationService) AddPayment(fileID uint, in IncorporationPaymentInput, userID uint) error {
	if err := checkAmount(in.Amount, false); err != nil {
		return err
	}
	in.Amount = round2(in.Amount)
	if in.Kind == "" {
		in.Kind = models.IncorporationPaymentOtro
	}
	if in.Kind != models.IncorporationPaymentAdelanto && in.Kind != models.IncorporationPaymentSaldo && in.Kind != models.IncorporationPaymentOtro {
		return errors.New("Tipo de cobro no válido")
	}
	if !catalogHas(incPaymentMethods, in.Method) {
		return errors.New("Elija el método de pago (Yape, transferencia, efectivo o a cuenta de contabilidad)")
	}
	onAccount := in.Method == incMethodAccount
	if onAccount {
		in.VoucherType, in.VoucherNumber = "", "" // no es un cobro: el comprobante lo emite Contabilidad al cobrar la deuda
	}
	if in.VoucherType != "" && !catalogHas(incVouchers, in.VoucherType) {
		return errors.New("Tipo de comprobante no válido")
	}
	if len([]rune(in.VoucherNumber)) > 30 || len([]rune(in.Notes)) > 255 {
		return errors.New("El número de comprobante (30) o la nota (255) son demasiado largos")
	}
	paidAt := todayLima()
	if d, err := optDate(in.PaidAt, "del cobro"); err != nil {
		return err
	} else if d != nil {
		paidAt = *d
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, true)
		if err != nil {
			return err
		}
		t := liveTotals(tx, f)
		if t.PayStatus == "sin_precio" {
			return errors.New("Defina primero el costo del trámite para poder registrar cobros")
		}
		if in.Amount > t.Total-t.Paid+incMoneyTol {
			return fmt.Errorf("El cobro (%s) supera el saldo pendiente (%s)", money(in.Amount), money(math.Max(t.Total-t.Paid, 0)))
		}
		p := models.IncorporationPayment{FileID: fileID, Kind: in.Kind, Amount: in.Amount, PaidAt: paidAt, Method: in.Method,
			VoucherType: in.VoucherType, VoucherNumber: strings.TrimSpace(in.VoucherNumber), Notes: strings.TrimSpace(in.Notes), CreatedBy: &userID}
		if incElectronicVouchers[p.VoucherType] {
			if r := findAdminReceipt(tx, p.VoucherNumber); r != nil {
				p.ReceiptID = &r.ID
			}
		}
		if onAccount {
			docID, err := createAccountDebt(tx, f, in.Kind, in.Amount, paidAt)
			if err != nil {
				return err
			}
			p.DocumentID = &docID
		}
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "payment", "", fmt.Sprintf("%s · %s · %s", money(p.Amount), catalogLabel(incPaymentMethods, p.Method), p.Kind))
	})
}

func voidReason(reason string) (string, error) {
	r := strings.TrimSpace(reason)
	if r == "" || len([]rune(r)) > 255 {
		return "", errors.New("Escriba el motivo de la anulación (hasta 255 caracteres)")
	}
	return r, nil
}

func (s *IncorporationService) VoidPayment(fileID, paymentID uint, reason string, userID uint) error {
	r, err := voidReason(reason)
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockOpenFile(tx, fileID, false); err != nil {
			return err
		}
		var p models.IncorporationPayment
		if err := tx.Where("id = ? AND file_id = ?", paymentID, fileID).First(&p).Error; err != nil {
			return errors.New("Cobro no encontrado")
		}
		if p.VoidedAt != nil {
			return errors.New("Ese cobro ya está anulado")
		}
		if p.DocumentID != nil { // a cuenta de contabilidad: se da de baja la deuda que se creó (si Contabilidad ya la cobró, no se puede)
			if _, err := debtsvc.NewService().WriteOffUnlinkedDebt(tx, *p.DocumentID, debtsvc.WriteoffActionEliminar, "Anulado desde Constitución de empresas: "+r, userID); err != nil {
				return fmt.Errorf("No se pudo anular la deuda en Contabilidad: %s. Gestione primero esa deuda desde la empresa", err.Error())
			}
		}
		now := time.Now()
		if err := tx.Model(&p).Updates(map[string]interface{}{"voided_at": now, "voided_by": userID, "void_reason": r}).Error; err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "payment_void", money(p.Amount), "Anulado: "+r)
	})
}

type IncorporationChargeInput struct {
	Concept   string  `json:"concept"`
	Amount    float64 `json:"amount"`
	Reason    string  `json:"reason"`
	ChargedAt string  `json:"charged_at"`
}

func (s *IncorporationService) AddCharge(fileID uint, in IncorporationChargeInput, userID uint) error {
	if !catalogHas(incChargeConcepts, in.Concept) {
		return errors.New("Elija el concepto del cargo")
	}
	if err := checkAmount(in.Amount, false); err != nil {
		return err
	}
	in.Amount = round2(in.Amount)
	reason := strings.TrimSpace(in.Reason)
	if len([]rune(reason)) > 255 || (in.Concept == "otro" && reason == "") {
		return errors.New("Explique el motivo del cargo (hasta 255 caracteres)")
	}
	at := todayLima()
	if d, err := optDate(in.ChargedAt, "del cargo"); err != nil {
		return err
	} else if d != nil {
		at = *d
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockOpenFile(tx, fileID, true); err != nil {
			return err
		}
		c := models.IncorporationCharge{FileID: fileID, Concept: in.Concept, Amount: in.Amount, Reason: reason, ChargedAt: at, CreatedBy: &userID}
		if err := tx.Create(&c).Error; err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "charge", "", fmt.Sprintf("%s · %s", catalogLabel(incChargeConcepts, c.Concept), money(c.Amount)))
	})
}

func (s *IncorporationService) VoidCharge(fileID, chargeID uint, reason string, userID uint) error {
	r, err := voidReason(reason)
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		var c models.IncorporationCharge
		if err := tx.Where("id = ? AND file_id = ?", chargeID, fileID).First(&c).Error; err != nil {
			return errors.New("Cargo no encontrado")
		}
		if c.VoidedAt != nil {
			return errors.New("Ese cargo ya está anulado")
		}
		t := liveTotals(tx, f)
		if t.Paid > t.Total-c.Amount+incMoneyTol {
			return errors.New("Ya se cobró más que el nuevo total; anule antes el cobro que corresponda")
		}
		if err := tx.Model(&c).Updates(map[string]interface{}{"voided_at": time.Now(), "voided_by": userID, "void_reason": r}).Error; err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "charge_void", catalogLabel(incChargeConcepts, c.Concept)+" · "+money(c.Amount), "Anulado: "+r)
	})
}

type IncorporationExpenseInput struct {
	Concept string  `json:"concept"`
	Amount  float64 `json:"amount"`
	PaidAt  string  `json:"paid_at"`
	PaidBy  string  `json:"paid_by"`
	Voucher string  `json:"voucher"`
	Notes   string  `json:"notes"`
}

// unconfirmIfOpen: un egreso nuevo o anulado en un expediente que sigue en curso obliga a confirmar de nuevo.
func unconfirmIfOpen(tx *gorm.DB, f *models.IncorporationFile) error {
	if f.Status == models.IncorporationStatusEnCurso && f.ExpensesConfirmedAt != nil {
		return tx.Model(f).Update("expenses_confirmed_at", nil).Error
	}
	return nil
}

func (s *IncorporationService) AddExpense(fileID uint, in IncorporationExpenseInput, userID uint) error {
	if !catalogHas(incExpenseConcepts, in.Concept) {
		return errors.New("Elija el concepto del egreso")
	}
	if err := checkAmount(in.Amount, true); err != nil {
		return err
	}
	in.Amount = round2(in.Amount)
	if in.PaidBy == "" {
		in.PaidBy = "estudio"
	}
	if in.PaidBy != "estudio" && in.PaidBy != "cliente" {
		return errors.New("Indique quién pagó: el estudio o el cliente")
	}
	if len([]rune(in.Voucher)) > 60 || len([]rune(in.Notes)) > 255 {
		return errors.New("El comprobante (60) o la nota (255) son demasiado largos")
	}
	paidAt, err := optDate(in.PaidAt, "del egreso")
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		e := models.IncorporationExpense{FileID: fileID, Concept: in.Concept, Amount: in.Amount, PaidAt: paidAt, PaidBy: in.PaidBy,
			Voucher: strings.TrimSpace(in.Voucher), Notes: strings.TrimSpace(in.Notes), CreatedBy: &userID}
		if err := tx.Create(&e).Error; err != nil {
			return err
		}
		if err := unconfirmIfOpen(tx, f); err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "expense", "", fmt.Sprintf("%s · %s · paga %s", catalogLabel(incExpenseConcepts, e.Concept), money(e.Amount), e.PaidBy))
	})
}

func (s *IncorporationService) VoidExpense(fileID, expenseID uint, reason string, userID uint) error {
	r, err := voidReason(reason)
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		var e models.IncorporationExpense
		if err := tx.Where("id = ? AND file_id = ?", expenseID, fileID).First(&e).Error; err != nil {
			return errors.New("Egreso no encontrado")
		}
		if e.VoidedAt != nil {
			return errors.New("Ese egreso ya está anulado")
		}
		if err := tx.Model(&e).Updates(map[string]interface{}{"voided_at": time.Now(), "voided_by": userID, "void_reason": r}).Error; err != nil {
			return err
		}
		if err := unconfirmIfOpen(tx, f); err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "expense_void", catalogLabel(incExpenseConcepts, e.Concept)+" · "+money(e.Amount), "Anulado: "+r)
	})
}

// PreloadExpenses D10: carga los costos estándar del plan que aún no estén registrados; la persona los confirma o corrige.
func (s *IncorporationService) PreloadExpenses(fileID, userID uint) (int, error) {
	added := 0
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		var plan models.IncorporationPlan
		if err := tx.First(&plan, f.PlanID).Error; err != nil {
			return errors.New("Plan no encontrado")
		}
		var have []string
		tx.Model(&models.IncorporationExpense{}).Where("file_id = ? AND voided_at IS NULL", fileID).Pluck("concept", &have)
		set := map[string]bool{}
		for _, h := range have {
			set[h] = true
		}
		for _, std := range incStandardExpenses(plan.Code) {
			if set[std.Key] {
				continue
			}
			e := models.IncorporationExpense{FileID: fileID, Concept: std.Key, Amount: std.Amount, PaidBy: "estudio", Notes: "Costo estándar", CreatedBy: &userID}
			if err := tx.Create(&e).Error; err != nil {
				return err
			}
			if err := incAudit(tx, fileID, userID, "expense", "", fmt.Sprintf("%s · %s · paga estudio (estándar)", catalogLabel(incExpenseConcepts, e.Concept), money(e.Amount))); err != nil {
				return err
			}
			added++
		}
		if added == 0 {
			return errors.New("Ya están registrados todos los costos estándar de este plan")
		}
		return unconfirmIfOpen(tx, f)
	})
	return added, err
}

// ConfirmExpenses D10: declara que los egresos del expediente están completos (puede ser ninguno). Sin esto no se puede terminar.
func (s *IncorporationService) ConfirmExpenses(fileID, userID uint) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		if f.ExpensesConfirmedAt != nil {
			return errors.New("Los egresos ya están confirmados")
		}
		now := time.Now()
		if err := tx.Model(f).Update("expenses_confirmed_at", now).Error; err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "expenses_confirmed", "", "Egresos confirmados")
	})
}

type IncorporationRefundInput struct {
	Amount float64 `json:"amount"`
	Method string  `json:"method"`
	Reason string  `json:"reason"`
}

func (s *IncorporationService) RequestRefund(fileID uint, in IncorporationRefundInput, userID uint) error {
	if err := checkAmount(in.Amount, false); err != nil {
		return err
	}
	in.Amount = round2(in.Amount)
	if !catalogHas(incMethods, in.Method) {
		return errors.New("Elija cómo se devuelve el dinero")
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" || len([]rune(reason)) > 255 {
		return errors.New("Escriba el motivo de la devolución (hasta 255 caracteres)")
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		if f.Status != models.IncorporationStatusAbandonado {
			return errors.New("Solo se devuelve dinero de un expediente abandonado")
		}
		ids := []uint{fileID}
		var committed float64
		tx.Model(&models.IncorporationRefund{}).Where("file_id = ? AND status <> ?", fileID, models.IncorporationRefundRechazada).Select("COALESCE(SUM(amount),0)").Scan(&committed)
		paid := sumByFile(tx, "incorporation_payments", ids, "")[fileID]
		var onAcct float64 // lo cargado a cuenta de contabilidad no es dinero recibido: no se devuelve
		tx.Model(&models.IncorporationPayment{}).Where("file_id = ? AND method = ? AND voided_at IS NULL", fileID, incMethodAccount).Select("COALESCE(SUM(amount),0)").Scan(&onAcct)
		paid -= onAcct
		if in.Amount > paid-committed+incMoneyTol {
			return fmt.Errorf("No se puede devolver %s: de lo cobrado (%s) ya hay %s en devoluciones", money(in.Amount), money(paid), money(committed))
		}
		r := models.IncorporationRefund{FileID: fileID, Amount: in.Amount, Method: in.Method, Reason: reason, Status: models.IncorporationRefundPendiente, RequestedBy: &userID}
		if err := tx.Create(&r).Error; err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "refund", "", fmt.Sprintf("Devolución pedida: %s · %s", money(r.Amount), reason))
	})
}

func (s *IncorporationService) DecideRefund(fileID, refundID uint, approve bool, note string, userID uint) error {
	note = strings.TrimSpace(note)
	if !approve && note == "" {
		return errors.New("Escriba por qué se rechaza la devolución")
	}
	if len([]rune(note)) > 255 {
		return errors.New("La nota es demasiado larga")
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockOpenFile(tx, fileID, false); err != nil {
			return err
		}
		var r models.IncorporationRefund
		if err := tx.Where("id = ? AND file_id = ?", refundID, fileID).First(&r).Error; err != nil {
			return errors.New("Devolución no encontrada")
		}
		if r.Status != models.IncorporationRefundPendiente {
			return errors.New("Esa devolución ya fue resuelta")
		}
		if r.RequestedBy != nil && *r.RequestedBy == userID {
			return errors.New("La devolución la aprueba otra persona: quien la pidió no puede aprobarla")
		}
		status, label := models.IncorporationRefundRechazada, "rechazada"
		if approve {
			status, label = models.IncorporationRefundAprobada, "aprobada"
		}
		now := time.Now()
		if err := tx.Model(&r).Updates(map[string]interface{}{"status": status, "decided_by": userID, "decided_at": now, "decision_note": note}).Error; err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "refund", money(r.Amount), "Devolución "+label)
	})
}

// ─────────────────────────────── Cobranzas (pendientes de cobro) ───────────────────────────────

const incBalanceSQL = `(f.base_price + COALESCE((SELECT SUM(c.amount) FROM incorporation_charges c WHERE c.file_id = f.id AND c.voided_at IS NULL), 0)
	- COALESCE((SELECT SUM(y.amount) FROM incorporation_payments y WHERE y.file_id = f.id AND y.voided_at IS NULL), 0))`

type IncorporationCollectionsParams struct {
	PlanCode      string
	Q             string
	ResponsibleID uint
	Page          int
	PerPage       int
}

type IncorporationCollectionsResult struct {
	Rows         []IncorporationFileDTO `json:"data"`
	Total        int64                  `json:"total"`
	Page         int                    `json:"page"`
	PerPage      int                    `json:"per_page"`
	TotalPages   int                    `json:"total_pages"`
	TotalBalance float64                `json:"total_balance"`
}

// ListCollections expedientes vigentes (en curso o terminados) con saldo por cobrar, del más antiguo al más reciente. Paginado en servidor.
// Los abandonados y anulados no son deuda y no aparecen.
func (s *IncorporationService) ListCollections(p IncorporationCollectionsParams) (*IncorporationCollectionsResult, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 {
		p.PerPage = 50
	}
	if p.PerPage > incMaxPerPage {
		p.PerPage = incMaxPerPage
	}
	q := database.DB.Table("incorporation_files AS f").Where("f.deleted_at IS NULL AND f.status IN ? AND f.base_price IS NOT NULL", []string{models.IncorporationStatusEnCurso, models.IncorporationStatusTerminado}).
		Where(incBalanceSQL + " > 0.004")
	if code := strings.TrimSpace(p.PlanCode); code != "" && code != "todos" {
		plan, err := s.planByCode(code)
		if err != nil {
			return nil, err
		}
		q = q.Where("f.plan_id = ?", plan.ID)
	}
	if p.ResponsibleID > 0 {
		q = q.Where("f.responsible_id = ?", p.ResponsibleID)
	}
	if t := strings.TrimSpace(p.Q); t != "" {
		like := "%" + escapeLike(t) + "%"
		cond := "f.business_name LIKE ? OR f.ruc LIKE ? OR f.applicant_id IN (SELECT id FROM incorporation_applicants WHERE name LIKE ? OR document LIKE ?)"
		args := []interface{}{like, like, like, like}
		if n, err := strconv.Atoi(t); err == nil {
			cond += " OR f.number = ?"
			args = append(args, n)
		}
		q = q.Where(cond, args...)
	}
	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, err
	}
	var sum struct{ S float64 }
	if err := q.Session(&gorm.Session{}).Select("COALESCE(SUM(" + incBalanceSQL + "),0) AS s").Scan(&sum).Error; err != nil {
		return nil, err
	}
	var files []models.IncorporationFile
	if err := q.Session(&gorm.Session{}).Select("f.*").Order("f.opened_at ASC, f.id ASC").Offset((p.Page - 1) * p.PerPage).Limit(p.PerPage).Find(&files).Error; err != nil {
		return nil, err
	}
	rows, err := s.buildFileDTOs(files)
	if err != nil {
		return nil, err
	}
	pages := int((total + int64(p.PerPage) - 1) / int64(p.PerPage))
	if pages < 1 {
		pages = 1
	}
	return &IncorporationCollectionsResult{Rows: rows, Total: total, Page: p.Page, PerPage: p.PerPage, TotalPages: pages, TotalBalance: round2(sum.S)}, nil
}

// createAccountDebt crea en la empresa del ERP la deuda de un cobro «a cuenta de contabilidad» (D12). Solo para clientes del
// estudio (los externos no tienen cuenta de contabilidad). El monto, el periodo (mes del cobro) y el texto salen del expediente.
func createAccountDebt(tx *gorm.DB, f *models.IncorporationFile, kind string, amount float64, at time.Time) (uint, error) {
	if f.CompanyID == nil {
		return 0, errors.New("Para cargar a cuenta de contabilidad el expediente debe tener la empresa enlazada")
	}
	var c models.Company
	if err := tx.Select("id, business_name, client_type").Where(companyVisibleSQL("companies")).First(&c, *f.CompanyID).Error; err != nil {
		return 0, errors.New("La empresa enlazada no está disponible")
	}
	if c.ClientType != models.CompanyClientTypeEstudio {
		return 0, errors.New("La empresa enlazada todavía es cliente externo: pásela a cliente del estudio para cargarle deudas")
	}
	var plan models.IncorporationPlan
	if err := tx.Select("code, kind").First(&plan, f.PlanID).Error; err != nil {
		return 0, err
	}
	what := "Constitución de empresa"
	if plan.Kind == models.IncorporationKindModificacion {
		what = "Modificación de empresa"
	}
	desc := fmt.Sprintf("%s %s-%d (%s)", what, plan.Code, f.Number, kind)
	return createManualDebtTx(tx, c.ID, at, &NewDebtInput{Description: desc, Amount: amount, AccountingPeriod: at.Format("2006-01")})
}

// accountDocs deudas de contabilidad enlazadas a los cobros «a cuenta» (una sola consulta).
func accountDocs(db *gorm.DB, payments []models.IncorporationPayment) map[uint]models.Document {
	ids := []uint{}
	for _, p := range payments {
		if p.DocumentID != nil {
			ids = append(ids, *p.DocumentID)
		}
	}
	out := map[uint]models.Document{}
	if len(ids) == 0 {
		return out
	}
	var docs []models.Document
	if err := db.Unscoped().Select("id, number, status, balance_amount").Where("id IN ?", ids).Find(&docs).Error; err == nil {
		for _, d := range docs {
			out[d.ID] = d
		}
	}
	return out
}
