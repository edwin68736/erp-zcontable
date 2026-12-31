package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Comprobantes de los cobros (D11): cada cobro lleva tipo y número; si es boleta o factura y el número existe entre los comprobantes
// que el ERP emitió para Administración, el cobro queda enlazado a ese comprobante. El reporte lista lo que falta completar.

// incElectronicVouchers tipos que se emiten por facturación electrónica y por tanto se pueden enlazar.
var incElectronicVouchers = map[string]bool{"boleta": true, "factura": true}

// findAdminReceipt busca un comprobante electrónico emitido para Administración por su número (serie-correlativo).
func findAdminReceipt(db *gorm.DB, number string) *models.TukifacFiscalReceipt {
	n := strings.TrimSpace(number)
	if n == "" {
		return nil
	}
	var r models.TukifacFiscalReceipt
	if err := db.Select("id, number, total").Where("area = ? AND UPPER(number) = ?", "administracion", strings.ToUpper(n)).First(&r).Error; err != nil {
		return nil
	}
	return &r
}

type IncorporationVoucherInput struct {
	VoucherType   string `json:"voucher_type"`
	VoucherNumber string `json:"voucher_number"`
}

// SetPaymentVoucher completa o corrige el comprobante de un cobro (no anulado, no «a cuenta»).
func (s *IncorporationService) SetPaymentVoucher(fileID, paymentID uint, in IncorporationVoucherInput, userID uint) error {
	vt, number := strings.TrimSpace(in.VoucherType), strings.TrimSpace(in.VoucherNumber)
	if !catalogHas(incVouchers, vt) {
		return errors.New("Elija el tipo de comprobante")
	}
	if number == "" || len([]rune(number)) > 30 {
		return errors.New("Escriba el número del comprobante (hasta 30 caracteres)")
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
			return errors.New("Ese cobro está anulado")
		}
		if p.Method == incMethodAccount {
			return errors.New("Un cobro a cuenta de contabilidad no lleva comprobante: lo emite Contabilidad al cobrar la deuda")
		}
		var receiptID *uint
		if incElectronicVouchers[vt] {
			if r := findAdminReceipt(tx, number); r != nil {
				receiptID = &r.ID
			}
		}
		old := p.VoucherType + " " + p.VoucherNumber
		if err := tx.Model(&p).Updates(map[string]interface{}{"voucher_type": vt, "voucher_number": number, "receipt_id": receiptID}).Error; err != nil {
			return err
		}
		return incAudit(tx, fileID, userID, "payment", strings.TrimSpace(old), fmt.Sprintf("Comprobante: %s %s", catalogLabel(incVouchers, vt), number))
	})
}

type IncorporationVoucherRow struct {
	PaymentID uint    `json:"payment_id"`
	FileID    uint    `json:"file_id"`
	FileCode  string  `json:"file_code"`
	Business  string  `json:"business_name"`
	Amount    float64 `json:"amount"`
	PaidAt    string  `json:"paid_at"`
	Method    string  `json:"method"`
	Voucher   string  `json:"voucher"` // «Boleta B001-12» o vacío
	Problem   string  `json:"problem"` // sin_comprobante | sin_vincular
}

type IncorporationVoucherPage struct {
	Rows       []IncorporationVoucherRow `json:"data"`
	Total      int64                     `json:"total"`
	Page       int                       `json:"page"`
	PerPage    int                       `json:"per_page"`
	TotalPages int                       `json:"total_pages"`
}

type IncorporationVoucherParams struct {
	Kind    string // sin_comprobante | sin_vincular
	Page    int
	PerPage int
}

// VouchersReport cobros (no anulados ni «a cuenta») sin comprobante, o con boleta/factura que no se encuentra entre los emitidos por el ERP.
func (s *IncorporationService) VouchersReport(p IncorporationVoucherParams) (*IncorporationVoucherPage, error) {
	q := database.DB.Table("incorporation_payments AS p").
		Joins("JOIN incorporation_files f ON f.id = p.file_id AND f.deleted_at IS NULL").
		Where("p.voided_at IS NULL AND p.method <> ?", incMethodAccount)
	switch p.Kind {
	case "sin_vincular":
		q = q.Where("p.voucher_type IN ? AND p.receipt_id IS NULL", []string{"boleta", "factura"})
	default:
		p.Kind = "sin_comprobante"
		q = q.Where("(p.voucher_type IS NULL OR p.voucher_type = '')")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	page, per := incPaging(p.Page, p.PerPage)
	var rows []struct {
		PaymentID     uint
		FileID        uint
		Number        int
		PlanCode      string
		BusinessName  string
		Amount        float64
		PaidAt        time.Time
		Method        string
		VoucherType   string
		VoucherNumber string
	}
	err := q.Joins("JOIN incorporation_plans pl ON pl.id = f.plan_id").
		Select("p.id AS payment_id, f.id AS file_id, f.number AS number, pl.code AS plan_code, f.business_name AS business_name, p.amount AS amount, p.paid_at AS paid_at, p.method AS method, p.voucher_type AS voucher_type, p.voucher_number AS voucher_number").
		Order("p.paid_at DESC, p.id DESC").Limit(per).Offset((page - 1) * per).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]IncorporationVoucherRow, 0, len(rows))
	for _, r := range rows {
		v := ""
		if r.VoucherType != "" {
			v = strings.TrimSpace(catalogLabel(incVouchers, r.VoucherType) + " " + r.VoucherNumber)
		}
		out = append(out, IncorporationVoucherRow{PaymentID: r.PaymentID, FileID: r.FileID, FileCode: fmt.Sprintf("%s-%d", r.PlanCode, r.Number), Business: r.BusinessName,
			Amount: r.Amount, PaidAt: r.PaidAt.Format(incDateLayout), Method: r.Method, Voucher: v, Problem: p.Kind})
	}
	return &IncorporationVoucherPage{Rows: out, Total: total, Page: page, PerPage: per, TotalPages: int((total + int64(per) - 1) / int64(per))}, nil
}
