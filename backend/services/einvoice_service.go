package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"miappfiber/config"
	"miappfiber/database"
	"miappfiber/models"
)

// Estados de la facturación electrónica de un comprobante (TukifacFiscalReceipt.EInvoiceStatus).
const (
	EInvoiceStatusNone     = ""         // comprobante interno (no se envía a SUNAT)
	EInvoiceStatusPending  = "pending"  // creado; aún sin hash (el facturador no lo ha firmado)
	EInvoiceStatusSigned   = "signed"   // ya hay hash y QR (el PDF es final); SUNAT aún no da veredicto
	EInvoiceStatusAccepted = "accepted" // SUNAT lo aceptó
	EInvoiceStatusObserved = "observed" // SUNAT lo aceptó con observaciones
	EInvoiceStatusRejected = "rejected" // SUNAT lo rechazó: hay que corregir y emitir de nuevo
	EInvoiceStatusError    = "error"    // el facturador no pudo enviarlo; se puede reintentar
)

const einvoiceMaxSubmitAttempts = 12

// EInvoiceService orquesta el envío de boletas y facturas al facturador y el seguimiento de su estado.
//
// Regla de fondo: el PDF se imprime con datos congelados al firmar (hash y QR) y NO depende de la respuesta
// de SUNAT. Por eso el ERP solo espera la firma (segundos) y deja el veredicto de SUNAT para después.
type EInvoiceService struct {
	settings  *EInvoiceSettingsService
	newClient func(baseURL, token string) *FacturadorClient
}

func NewEInvoiceService() *EInvoiceService {
	return &EInvoiceService{settings: NewEInvoiceSettingsService(), newClient: NewFacturadorClient}
}

type einvoiceContext struct {
	settings *models.EInvoiceSettings
	secrets  *EInvoiceSecrets
	client   *FacturadorClient
	emitter  EInvoiceEmitter
}

func (s *EInvoiceService) load() (*einvoiceContext, error) {
	set, err := s.settings.Get()
	if err != nil {
		return nil, err
	}
	if set.FacturadorURL == "" || set.TokenSealed == "" {
		return nil, ErrEInvoiceNotConfigured
	}
	sec, err := s.settings.Secrets(set)
	if err != nil {
		return nil, err
	}
	var firm models.FirmConfig
	if err := database.DB.First(&firm).Error; err != nil {
		return nil, errors.New("falta la configuración del estudio (RUC y dirección)")
	}
	return &einvoiceContext{
		settings: set, secrets: sec, client: s.newClient(set.FacturadorURL, sec.Token),
		emitter: EInvoiceEmitter{
			RUC: strings.TrimSpace(firm.RUC), LegalName: strings.TrimSpace(firm.Name), TradeName: set.TradeName,
			Address: strings.TrimSpace(firm.Address), Ubigeo: set.Ubigeo, Department: set.Department,
			Province: set.Province, District: set.District,
		},
	}, nil
}

// EnsureReady verifica, ANTES de reservar un correlativo, que se pueda emitir electrónicamente.
func (s *EInvoiceService) EnsureReady() error {
	set, err := s.settings.Get()
	if err != nil {
		return err
	}
	if !set.Enabled {
		return ErrEInvoiceDisabled
	}
	if set.FacturadorURL == "" || set.TokenSealed == "" {
		return ErrEInvoiceNotConfigured
	}
	if set.LastSyncAt == nil {
		return ErrEInvoiceNotSynced
	}
	return nil
}

// EInvoiceTransferError el RUC del estudio ya está registrado en el facturador con otro sistema (p. ej. Tukifac).
// No es un fallo: el usuario decide si pide que pase a este ERP; un administrador del facturador lo aprueba.
type EInvoiceTransferError struct {
	RUC             string
	CurrentConsumer string
	Requested       bool // ya se pidió el traspaso y falta que lo apruebe un administrador del facturador
}

func (e *EInvoiceTransferError) Error() string {
	if e.Requested {
		return fmt.Sprintf("Se pidió que el RUC %s pase a este ERP; falta que un administrador del facturador lo apruebe.", e.RUC)
	}
	return fmt.Sprintf("El RUC %s ya está registrado en el facturador con el sistema «%s».", e.RUC, e.CurrentConsumer)
}

// companySyncPayload datos del emisor y su modo de envío para el facturador.
func (c *einvoiceContext) companySyncPayload() FacturadorCompanySync {
	set, sec := c.settings, c.secrets
	p := FacturadorCompanySync{
		"ruc":       c.emitter.RUC,
		"send_mode": set.SendMode,
		"ambiente":  set.Environment,
		"enabled":   true,
		// Siempre automático: el ERP no tiene envío manual, y un documento en cola sin enviar quedaría esperando.
		"automatic_send": true,
		"email_enabled":  false, // el correo y el PDF los resuelve el ERP
	}
	if set.SendMode == models.EInvoiceModePSE {
		p["provider"] = set.Provider
		if set.PseUser != "" {
			p["pse_user"] = set.PseUser
		}
		if sec.PseSecret != "" {
			p["pse_token"] = sec.PseSecret
			p["pse_password"] = sec.PseSecret
		}
	} else {
		p["provider"] = "sunat"
	}
	if set.SolUser != "" {
		// SUNAT autentica con RUC + usuario secundario (ej. 20123456789MODDATOS).
		user := set.SolUser
		if !strings.HasPrefix(user, c.emitter.RUC) {
			user = c.emitter.RUC + user
		}
		p["sol_user"] = user
	}
	if sec.SolPass != "" {
		p["sol_password"] = sec.SolPass
	}
	if sec.CertificatePEM != "" {
		p["certificate_base64"] = sec.CertificatePEM
	}
	return p
}

// SyncAndTest registra al emisor en el facturador y prueba la conexión con su PSE/SUNAT. Si el RUC ya pertenece a otro
// sistema devuelve *EInvoiceTransferError; con requestTransfer deja pedido el traspaso (lo aprueba el facturador).
func (s *EInvoiceService) SyncAndTest(ctx context.Context, requestTransfer bool) (status, message string, err error) {
	c, err := s.load()
	if err != nil {
		return "", "", err
	}
	if err := s.settings.validateEmitter(c.settings); err != nil {
		return "", "", err
	}
	payload := c.companySyncPayload()
	if requestTransfer {
		payload["request_transfer"] = true
	}
	if err := c.client.CompanySync(ctx, payload); err != nil {
		var fe *FacturadorError
		if errors.As(err, &fe) && fe.Status == 409 && fe.Code == "ruc_assigned" {
			terr := &EInvoiceTransferError{RUC: c.emitter.RUC, CurrentConsumer: fe.CurrentConsumer, Requested: fe.TransferRequested}
			state := "transfer_required"
			if terr.Requested {
				state = "transfer_pending"
			}
			s.settings.markTest(c.settings, state, terr.Error(), false)
			return state, terr.Error(), terr
		}
		s.settings.markTest(c.settings, "error", err.Error(), false)
		return "error", err.Error(), err
	}
	status, message, err = c.client.TestConnection(ctx, c.emitter.RUC)
	if err != nil {
		s.settings.markTest(c.settings, "error", err.Error(), true)
		return "error", err.Error(), err
	}
	s.settings.markTest(c.settings, status, message, true)
	return status, message, nil
}

func backoff(attempt int) time.Duration {
	d := 15 * time.Second
	for i := 0; i < attempt && d < 30*time.Minute; i++ {
		d *= 2
	}
	if d > 30*time.Minute {
		d = 30 * time.Minute
	}
	return d
}

func (s *EInvoiceService) updateReceipt(id uint, fields map[string]any) error {
	return database.DB.Model(&models.TukifacFiscalReceipt{}).Where("id = ?", id).Updates(fields).Error
}

func (s *EInvoiceService) loadReceipt(id uint) (*models.TukifacFiscalReceipt, []models.FiscalReceiptLine, error) {
	var rec models.TukifacFiscalReceipt
	if err := database.DB.First(&rec, id).Error; err != nil {
		return nil, nil, errors.New("comprobante no encontrado")
	}
	var lines []models.FiscalReceiptLine
	if err := database.DB.Where("fiscal_receipt_id = ?", id).Order("sort_order ASC, id ASC").Find(&lines).Error; err != nil {
		return nil, nil, err
	}
	return &rec, lines, nil
}

// Submit envía el comprobante al facturador (una sola vez: si ya tiene identificador, no hace nada).
func (s *EInvoiceService) Submit(ctx context.Context, id uint) error {
	rec, lines, err := s.loadReceipt(id)
	if err != nil {
		return err
	}
	if rec.FacturadorUUID != "" || rec.EInvoiceStatus == EInvoiceStatusNone {
		return nil
	}
	if rec.EInvoiceStatus != EInvoiceStatusPending && rec.EInvoiceStatus != EInvoiceStatusError {
		return nil
	}
	c, err := s.load()
	if err != nil {
		return s.failSubmit(rec, err, false)
	}
	if !c.settings.Enabled {
		return s.failSubmit(rec, ErrEInvoiceDisabled, false)
	}
	doc, _, err := BuildEInvoiceDocument(rec, lines, c.emitter)
	if err != nil {
		return s.failSubmit(rec, err, false)
	}
	uuid, _, err := c.client.Emit(ctx, &FacturadorEmitRequest{
		SaleID:         rec.ID,
		RUC:            c.emitter.RUC,
		IdempotencyKey: fmt.Sprintf("erp-receipt-%d", rec.ID),
		AutomaticSend:  true,
		Document:       doc,
	})
	if err != nil {
		var fe *FacturadorError
		transient := !errors.As(err, &fe) || fe.Transient()
		return s.failSubmit(rec, err, transient)
	}
	return s.updateReceipt(rec.ID, map[string]any{
		"facturador_uuid":           uuid,
		"e_invoice_status":          EInvoiceStatusPending,
		"e_invoice_attempts":        0,
		"e_invoice_next_attempt_at": time.Now().Add(2 * time.Second),
		"e_invoice_last_error":      "",
	})
}

// failSubmit registra el fallo. Un error transitorio se reintenta con espera creciente; uno de datos no.
func (s *EInvoiceService) failSubmit(rec *models.TukifacFiscalReceipt, cause error, transient bool) error {
	attempts := rec.EInvoiceAttempts + 1
	msg := cause.Error()
	if len(msg) > 480 {
		msg = msg[:480]
	}
	fields := map[string]any{"e_invoice_attempts": attempts, "e_invoice_last_error": msg}
	if transient && attempts < einvoiceMaxSubmitAttempts {
		fields["e_invoice_status"] = EInvoiceStatusPending
		fields["e_invoice_next_attempt_at"] = time.Now().Add(backoff(attempts))
	} else {
		fields["e_invoice_status"] = EInvoiceStatusError
		fields["e_invoice_next_attempt_at"] = nil
	}
	if err := s.updateReceipt(rec.ID, fields); err != nil {
		return err
	}
	return cause
}

// Refresh consulta el estado en el facturador y lo refleja en el comprobante. Al aparecer el hash lo congela
// junto con el QR (una sola vez); al llegar el veredicto de SUNAT guarda código, mensaje, XML firmado y CDR.
func (s *EInvoiceService) Refresh(ctx context.Context, id uint) error {
	rec, _, err := s.loadReceipt(id)
	if err != nil {
		return err
	}
	if rec.FacturadorUUID == "" || rec.EInvoiceStatus == EInvoiceStatusNone {
		return nil
	}
	c, err := s.load()
	if err != nil {
		return err
	}
	doc, err := c.client.Document(ctx, rec.FacturadorUUID)
	if err != nil {
		attempts := rec.EInvoiceAttempts + 1
		fields := map[string]any{
			"e_invoice_attempts": attempts, "e_invoice_last_error": einvoiceTruncate(err.Error(), 480),
			"e_invoice_next_attempt_at": time.Now().Add(backoff(attempts)),
		}
		// El facturador responde 403/404 de forma permanente (token cambiado, otro tenant o comprobante inexistente):
		// no se queda «Firmando…» para siempre; pasa a error y se puede reintentar.
		var fe *FacturadorError
		if errors.As(err, &fe) && (fe.Status == 403 || fe.Status == 404) && attempts >= einvoiceMaxSubmitAttempts {
			fields["e_invoice_status"] = EInvoiceStatusError
			fields["e_invoice_next_attempt_at"] = nil
		}
		_ = s.updateReceipt(rec.ID, fields)
		return err
	}

	fields := map[string]any{"e_invoice_last_error": ""}
	status := rec.EInvoiceStatus

	// El hash se congela la primera vez y no vuelve a cambiar: el PDF queda siempre igual.
	if rec.SunatHash == "" && doc.Hash != "" {
		qr, qerr := BuildEInvoiceQR(rec, c.emitter.RUC, doc.Hash)
		if qerr != nil {
			return qerr
		}
		fields["sunat_hash"] = doc.Hash
		fields["qr_data"] = qr
		if status == EInvoiceStatusPending {
			status = EInvoiceStatusSigned
		}
	} else if rec.SunatHash != "" && doc.Hash != "" && doc.Hash != rec.SunatHash {
		log.Printf("einvoice: el hash del comprobante %d cambió en el facturador; se conserva el impreso", rec.ID)
	}

	switch doc.Status {
	case "accepted":
		status = EInvoiceStatusAccepted
	case "observed":
		status = EInvoiceStatusObserved
	case "rejected":
		status = EInvoiceStatusRejected
	case "error":
		status = EInvoiceStatusError
	}
	if doc.SunatCode != "" {
		fields["sunat_code"] = doc.SunatCode
	}
	if doc.SunatMessage != "" {
		fields["sunat_message"] = einvoiceTruncate(doc.SunatMessage, 480)
	}
	fields["e_invoice_status"] = status

	switch status {
	case EInvoiceStatusAccepted, EInvoiceStatusObserved:
		if rec.SunatAcceptedAt == nil {
			fields["sunat_accepted_at"] = time.Now()
		}
		fields["e_invoice_next_attempt_at"] = nil
		s.storeFiles(ctx, c.client, rec, fields)
		s.recoverHashFromSignedXML(rec, c.emitter.RUC, fields)
	case EInvoiceStatusRejected, EInvoiceStatusError:
		fields["e_invoice_next_attempt_at"] = nil
		if doc.SunatMessage == "" && status == EInvoiceStatusError {
			fields["e_invoice_last_error"] = "el facturador no pudo enviarlo a SUNAT"
		}
	default:
		// Sin veredicto: se vuelve a preguntar cada vez más tarde (SUNAT puede tardar o estar caído).
		attempts := rec.EInvoiceAttempts
		if rec.SunatHash != "" || doc.Hash != "" {
			attempts++
		}
		fields["e_invoice_attempts"] = attempts
		wait := 2 * time.Second
		if rec.SunatHash != "" || doc.Hash != "" {
			wait = backoff(attempts)
			if wait < time.Minute {
				wait = time.Minute
			}
		}
		fields["e_invoice_next_attempt_at"] = time.Now().Add(wait)
	}
	if err := s.updateReceipt(rec.ID, fields); err != nil {
		return err
	}
	// Una nota de crédito que SUNAT aceptó deja sin efecto el comprobante que corrige.
	if rec.DocumentTypeID == models.FiscalDocTypeCreditNote && (status == EInvoiceStatusAccepted || status == EInvoiceStatusObserved) {
		return applyCreditNoteAcceptance(rec)
	}
	return nil
}

func einvoiceTruncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// digestValueRe valor resumen (DigestValue) de la firma del XML.
var digestValueRe = regexp.MustCompile(`<(?:\w+:)?DigestValue[^>]*>\s*([^<\s]+)\s*<`)

// recoverHashFromSignedXML respaldo para un comprobante que SUNAT ya respondió y cuyo hash el facturador no entregó:
// el valor resumen es el DigestValue del XML firmado, así que se toma de ahí (y se congela con su QR) para que el PDF
// no quede bloqueado. No hace nada si ya hay hash.
func (s *EInvoiceService) recoverHashFromSignedXML(rec *models.TukifacFiscalReceipt, emitterRUC string, fields map[string]any) {
	if rec.SunatHash != "" {
		return
	}
	if _, ok := fields["sunat_hash"]; ok {
		return
	}
	rel := rec.XmlSignedPath
	if v, ok := fields["xml_signed_path"].(string); ok && v != "" {
		rel = v
	}
	if rel == "" {
		return
	}
	data, err := os.ReadFile(filepath.Join(config.AppConfig.StoragePath, filepath.FromSlash(rel)))
	if err != nil {
		return
	}
	m := digestValueRe.FindSubmatch(data)
	if m == nil {
		return
	}
	hash := string(m[1])
	qr, err := BuildEInvoiceQR(rec, emitterRUC, hash)
	if err != nil {
		return
	}
	fields["sunat_hash"] = hash
	fields["qr_data"] = qr
}

// storeFiles guarda el XML firmado y el CDR para no depender del facturador si hay que consultarlos.
func (s *EInvoiceService) storeFiles(ctx context.Context, cl *FacturadorClient, rec *models.TukifacFiscalReceipt, fields map[string]any) {
	save := func(kind, name, field string) {
		if rec.FacturadorUUID == "" {
			return
		}
		data, err := cl.Download(ctx, rec.FacturadorUUID, kind)
		if err != nil || len(data) == 0 {
			return
		}
		rel := filepath.Join("einvoice", fmt.Sprintf("%d", rec.ID), name)
		full := filepath.Join(config.AppConfig.StoragePath, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return
		}
		if err := os.WriteFile(full, data, 0o644); err == nil {
			fields[field] = filepath.ToSlash(rel)
		}
	}
	if rec.XmlSignedPath == "" {
		save("signed_xml", "firmado.xml", "xml_signed_path")
	}
	if rec.CdrPath == "" {
		save("cdr", "cdr.zip", "cdr_path")
	}
}

// Process envía (si falta) y espera hasta `wait` a que el comprobante quede firmado (con hash). No espera a SUNAT.
func (s *EInvoiceService) Process(ctx context.Context, id uint, wait time.Duration) error {
	if err := s.Submit(ctx, id); err != nil {
		return err
	}
	deadline := time.Now().Add(wait)
	for {
		if err := s.Refresh(ctx, id); err != nil {
			return err
		}
		var rec models.TukifacFiscalReceipt
		if err := database.DB.Select("id", "sunat_hash", "e_invoice_status").First(&rec, id).Error; err != nil {
			return err
		}
		if rec.SunatHash != "" || rec.EInvoiceStatus == EInvoiceStatusRejected || rec.EInvoiceStatus == EInvoiceStatusError {
			return nil
		}
		if time.Now().After(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

var einvoiceInFlight sync.Map

// ProcessAsync envía y sigue el comprobante en segundo plano (sin bloquear la respuesta al usuario).
func (s *EInvoiceService) ProcessAsync(id uint) {
	if _, busy := einvoiceInFlight.LoadOrStore(id, struct{}{}); busy {
		return
	}
	go func() {
		defer einvoiceInFlight.Delete(id)
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := s.Process(ctx, id, 60*time.Second); err != nil {
			log.Printf("einvoice: comprobante %d: %v", id, err)
		}
	}()
}

// RunDue atiende los comprobantes pendientes cuyo turno ya llegó (lo ejecuta el proceso periódico).
func (s *EInvoiceService) RunDue(ctx context.Context) {
	var ids []uint
	database.DB.Model(&models.TukifacFiscalReceipt{}).
		Where("e_invoice_status IN ? AND (e_invoice_next_attempt_at IS NULL OR e_invoice_next_attempt_at <= ?)",
			[]string{EInvoiceStatusPending, EInvoiceStatusSigned}, time.Now()).
		Order("id ASC").Limit(25).Pluck("id", &ids)
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		if _, busy := einvoiceInFlight.LoadOrStore(id, struct{}{}); busy {
			continue
		}
		func() {
			defer einvoiceInFlight.Delete(id)
			cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
			defer cancel()
			if err := s.Submit(cctx, id); err != nil {
				log.Printf("einvoice: envío del comprobante %d: %v", id, err)
				return
			}
			if err := s.Refresh(cctx, id); err != nil {
				log.Printf("einvoice: consulta del comprobante %d: %v", id, err)
			}
		}()
	}
}

// Retry vuelve a intentar un comprobante en error (o rechazado por un fallo del servicio): lo manda de nuevo al
// facturador o, si ya estaba allá, le pide reenviarlo a SUNAT.
func (s *EInvoiceService) Retry(ctx context.Context, id uint) error {
	rec, _, err := s.loadReceipt(id)
	if err != nil {
		return err
	}
	if rec.EInvoiceStatus != EInvoiceStatusError && rec.EInvoiceStatus != EInvoiceStatusPending {
		return errors.New("este comprobante no está en error")
	}
	if rec.FacturadorUUID != "" {
		c, err := s.load()
		if err != nil {
			return err
		}
		if err := c.client.Retry(ctx, rec.FacturadorUUID); err != nil {
			return err
		}
	}
	if err := s.updateReceipt(id, map[string]any{
		"e_invoice_status": EInvoiceStatusPending, "e_invoice_attempts": 0,
		"e_invoice_next_attempt_at": nil, "e_invoice_last_error": "",
	}); err != nil {
		return err
	}
	s.ProcessAsync(id)
	return nil
}

// StartEInvoiceWorker revisa cada 20 s los comprobantes que esperan envío o veredicto.
func StartEInvoiceWorker() {
	svc := NewEInvoiceService()
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for range t.C {
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("einvoice: worker: %v", r)
					}
				}()
				svc.RunDue(context.Background())
			}()
		}
	}()
}
