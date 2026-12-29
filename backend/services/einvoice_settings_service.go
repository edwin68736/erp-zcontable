package services

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

var (
	ErrEInvoiceDisabled      = errors.New("la facturación electrónica no está habilitada en Ajustes")
	ErrEInvoiceNotConfigured = errors.New("falta configurar el facturador electrónico en Ajustes (dirección y token)")
	ErrEInvoiceNotSynced     = errors.New("la configuración de facturación cambió o aún no se registró al emisor: en Ajustes → Facturación electrónica pulse «Probar conexión y registrar emisor»")
	ubigeoRe                 = regexp.MustCompile(`^\d{6}$`)
)

// EInvoiceSettingsInput lo que se envía desde Ajustes. Los secretos son de solo escritura: vacío = conservar
// el valor guardado.
type EInvoiceSettingsInput struct {
	Enabled       *bool  `json:"enabled"`
	FacturadorURL string `json:"facturador_url"`
	Token         string `json:"token"`
	Environment   string `json:"environment"`
	SendMode      string `json:"send_mode"`
	Provider      string `json:"provider"`
	PseUser       string `json:"pse_user"`
	PseSecret     string `json:"pse_secret"`
	SolUser       string `json:"sol_user"`
	SolPass       string `json:"sol_pass"`
	// CertificatePEM: PEM con certificado y clave privada (texto) o ese mismo PEM en base64.
	CertificatePEM string `json:"certificate_pem"`
	AutomaticSend  *bool  `json:"automatic_send"`
	TradeName      string `json:"trade_name"`
	Ubigeo         string `json:"ubigeo"`
	Department     string `json:"department"`
	Province       string `json:"province"`
	District       string `json:"district"`
}

// EInvoiceSecrets secretos ya descifrados, solo para uso interno (nunca se serializan).
type EInvoiceSecrets struct {
	Token          string
	PseSecret      string
	SolPass        string
	CertificatePEM string // PEM en base64, listo para el facturador
}

type EInvoiceSettingsService struct{}

func NewEInvoiceSettingsService() *EInvoiceSettingsService { return &EInvoiceSettingsService{} }

func fillConfigured(s *models.EInvoiceSettings) {
	s.TokenConfigured = s.TokenSealed != ""
	s.PseSecretConfigured = s.PseSecretSealed != ""
	s.SolPassConfigured = s.SolPassSealed != ""
	s.CertificateConfigured = s.CertificateSealed != ""
}

// Get devuelve la configuración (creándola con valores por defecto si aún no existe).
func (s *EInvoiceSettingsService) Get() (*models.EInvoiceSettings, error) {
	var row models.EInvoiceSettings
	err := database.DB.Order("id ASC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row = models.EInvoiceSettings{
			Environment:   models.EInvoiceEnvPruebas,
			SendMode:      models.EInvoiceModePSE,
			Provider:      models.EInvoiceProviderValidaPSE,
			AutomaticSend: true,
		}
		if err := database.DB.Create(&row).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	fillConfigured(&row)
	return &row, nil
}

// Secrets descifra los secretos guardados.
func (s *EInvoiceSettingsService) Secrets(row *models.EInvoiceSettings) (*EInvoiceSecrets, error) {
	open := func(sealed string) (string, error) {
		if sealed == "" {
			return "", nil
		}
		return openSecret(sealed)
	}
	var out EInvoiceSecrets
	var err error
	if out.Token, err = open(row.TokenSealed); err != nil {
		return nil, fmt.Errorf("token del facturador: %w", err)
	}
	if out.PseSecret, err = open(row.PseSecretSealed); err != nil {
		return nil, fmt.Errorf("clave del PSE: %w", err)
	}
	if out.SolPass, err = open(row.SolPassSealed); err != nil {
		return nil, fmt.Errorf("clave SOL: %w", err)
	}
	if out.CertificatePEM, err = open(row.CertificateSealed); err != nil {
		return nil, fmt.Errorf("certificado: %w", err)
	}
	return &out, nil
}

func normalizeFacturadorURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("la dirección del facturador debe empezar con https://")
	}
	if u.Scheme == "http" {
		host := u.Hostname()
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			return "", errors.New("la dirección del facturador debe usar https (http solo se permite en localhost)")
		}
	}
	if u.User != nil {
		return "", errors.New("la dirección del facturador no debe llevar usuario ni clave")
	}
	u.RawQuery, u.Fragment = "", ""
	return strings.TrimRight(u.String(), "/"), nil
}

// normalizeCertificatePEM acepta el PEM en texto o en base64 y devuelve base64 del PEM; exige certificado y clave.
func normalizeCertificatePEM(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	pemText := raw
	if !strings.Contains(raw, "-----BEGIN") {
		dec, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(raw), ""))
		if err != nil {
			return "", errors.New("el certificado debe ser un archivo PEM (texto o base64)")
		}
		pemText = string(dec)
	}
	if !strings.Contains(pemText, "BEGIN CERTIFICATE") || !strings.Contains(pemText, "PRIVATE KEY") {
		return "", errors.New("el PEM debe contener el certificado y la clave privada")
	}
	return base64.StdEncoding.EncodeToString([]byte(pemText)), nil
}

func sealIfSet(plain string) (string, bool, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", false, nil
	}
	sealed, err := sealSecret(plain)
	return sealed, true, err
}

// Save valida y guarda la configuración. Devuelve la fila ya sin secretos.
func (s *EInvoiceSettingsService) Save(in *EInvoiceSettingsInput) (*models.EInvoiceSettings, error) {
	if in == nil {
		return nil, errors.New("datos inválidos")
	}
	row, err := s.Get()
	if err != nil {
		return nil, err
	}

	before := syncFingerprint(row)
	urlChanged := false
	if in.FacturadorURL != "" {
		u, err := normalizeFacturadorURL(in.FacturadorURL)
		if err != nil {
			return nil, err
		}
		urlChanged = u != row.FacturadorURL
		row.FacturadorURL = u
	}
	if v := strings.ToLower(strings.TrimSpace(in.Environment)); v != "" {
		if v != models.EInvoiceEnvPruebas && v != models.EInvoiceEnvProduccion {
			return nil, errors.New("el ambiente debe ser pruebas o produccion")
		}
		row.Environment = v
	}
	if v := strings.ToLower(strings.TrimSpace(in.SendMode)); v != "" {
		if v != models.EInvoiceModePSE && v != models.EInvoiceModeSunatDirect {
			return nil, errors.New("el modo de envío debe ser pse o sunat_direct")
		}
		row.SendMode = v
	}
	if v := strings.ToLower(strings.TrimSpace(in.Provider)); v != "" {
		if v != models.EInvoiceProviderValidaPSE && v != models.EInvoiceProviderPSEApp {
			return nil, errors.New("el proveedor PSE debe ser validapse o pseapp")
		}
		row.Provider = v
	}
	if in.AutomaticSend != nil {
		row.AutomaticSend = *in.AutomaticSend
	}
	row.PseUser = strings.TrimSpace(in.PseUser)
	row.SolUser = strings.ToUpper(strings.TrimSpace(in.SolUser))
	row.TradeName = strings.TrimSpace(in.TradeName)
	row.Department = strings.TrimSpace(in.Department)
	row.Province = strings.TrimSpace(in.Province)
	row.District = strings.TrimSpace(in.District)
	if u := strings.TrimSpace(in.Ubigeo); u != "" {
		if !ubigeoRe.MatchString(u) {
			return nil, errors.New("el ubigeo debe tener 6 dígitos")
		}
		row.Ubigeo = u
	}

	if urlChanged && strings.TrimSpace(in.Token) == "" {
		// El token es de ese facturador: no se envía a otra dirección.
		row.TokenSealed = ""
	}
	secretsChanged := urlChanged
	if sealed, ok, err := sealIfSet(in.Token); err != nil {
		return nil, err
	} else if ok {
		row.TokenSealed = sealed
		secretsChanged = true
	}
	if sealed, ok, err := sealIfSet(in.PseSecret); err != nil {
		return nil, err
	} else if ok {
		row.PseSecretSealed = sealed
		secretsChanged = true
	}
	if sealed, ok, err := sealIfSet(in.SolPass); err != nil {
		return nil, err
	} else if ok {
		row.SolPassSealed = sealed
		secretsChanged = true
	}
	if cert, err := normalizeCertificatePEM(in.CertificatePEM); err != nil {
		return nil, err
	} else if cert != "" {
		sealed, err := sealSecret(cert)
		if err != nil {
			return nil, err
		}
		row.CertificateSealed = sealed
		secretsChanged = true
	}
	// Ambiente, modalidad, proveedor, credenciales o certificado nuevos: el facturador no los conoce hasta que se
	// vuelva a registrar al emisor. Mientras tanto no se emite (EnsureReady), para no firmar en un ambiente
	// distinto del que muestra el ERP.
	if secretsChanged || syncFingerprint(row) != before {
		row.LastSyncAt = nil
	}

	if in.Enabled != nil {
		if *in.Enabled {
			if row.FacturadorURL == "" || row.TokenSealed == "" {
				return nil, ErrEInvoiceNotConfigured
			}
			if err := s.validateEmitter(row); err != nil {
				return nil, err
			}
		}
		row.Enabled = *in.Enabled
	}

	if err := database.DB.Save(row).Error; err != nil {
		return nil, err
	}
	fillConfigured(row)
	return row, nil
}

// syncFingerprint resume lo que el facturador debe conocer del emisor (se envía en company-sync).
func syncFingerprint(row *models.EInvoiceSettings) string {
	return strings.Join([]string{row.Environment, row.SendMode, row.Provider, row.PseUser, row.SolUser, row.FacturadorURL}, "|")
}

// Connect conecta el ERP con el facturador sin copiar tokens a mano: canjea el código de enlace (generado en el
// panel del facturador) por el token de este ERP y lo deja guardado, cifrado, junto con la dirección. No cambia
// el ambiente ni habilita la emisión: eso se decide después, con los datos del emisor completos.
func (s *EInvoiceSettingsService) Connect(ctx context.Context, rawURL, code string) (*models.EInvoiceSettings, *FacturadorConnection, error) {
	row, err := s.Get()
	if err != nil {
		return nil, nil, err
	}
	base, err := normalizeFacturadorURL(rawURL)
	if err != nil {
		return nil, nil, err
	}
	if base == "" {
		base = row.FacturadorURL
	}
	if base == "" {
		return nil, nil, errors.New("escriba la dirección del facturador")
	}
	if strings.TrimSpace(code) == "" {
		return nil, nil, errors.New("escriba el código de enlace que muestra el panel del facturador")
	}
	conn, err := RedeemFacturadorCode(ctx, base, code, nil)
	if err != nil {
		return nil, nil, err
	}
	sealed, err := sealSecret(conn.Token)
	if err != nil {
		return nil, nil, err
	}
	row.FacturadorURL = base
	row.TokenSealed = sealed
	row.LastTestStatus, row.LastTestMessage, row.LastTestAt, row.LastSyncAt = "", "", nil, nil
	if err := database.DB.Save(row).Error; err != nil {
		return nil, nil, err
	}
	fillConfigured(row)
	return row, conn, nil
}

// validateEmitter comprueba que, para emitir, existan los datos del emisor y las credenciales del modo elegido.
func (s *EInvoiceSettingsService) validateEmitter(row *models.EInvoiceSettings) error {
	var firm models.FirmConfig
	if err := database.DB.First(&firm).Error; err != nil || strings.TrimSpace(firm.RUC) == "" {
		return errors.New("complete el RUC y la dirección del estudio en Configuración del estudio")
	}
	if !ubigeoRe.MatchString(row.Ubigeo) {
		return errors.New("indique el ubigeo (6 dígitos) del domicilio fiscal del estudio")
	}
	switch row.SendMode {
	case models.EInvoiceModePSE:
		if row.PseSecretSealed == "" {
			return errors.New("indique la clave o token del PSE")
		}
		if row.Provider == models.EInvoiceProviderValidaPSE && strings.TrimSpace(row.PseUser) == "" {
			return errors.New("indique el usuario del PSE")
		}
	case models.EInvoiceModeSunatDirect:
		if row.SolUser == "" || row.SolPassSealed == "" || row.CertificateSealed == "" {
			return errors.New("SUNAT directa requiere usuario SOL, clave SOL y certificado digital")
		}
	}
	return nil
}

// markTest guarda el resultado de la última prueba de conexión.
func (s *EInvoiceSettingsService) markTest(row *models.EInvoiceSettings, status, message string, synced bool) {
	now := time.Now()
	row.LastTestStatus = status
	if len(message) > 480 {
		message = message[:480]
	}
	row.LastTestMessage = message
	row.LastTestAt = &now
	if synced {
		row.LastSyncAt = &now
	}
	_ = database.DB.Model(row).Select("last_test_status", "last_test_message", "last_test_at", "last_sync_at").Updates(row).Error
}
