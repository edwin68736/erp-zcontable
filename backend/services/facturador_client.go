package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// FacturadorClient habla con el facturador electrónico (API fiscal asíncrona). El ERP solo le envía el JSON
// del comprobante y consulta su estado: el facturador genera el XML, lo firma y lo envía a SUNAT.
type FacturadorClient struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewFacturadorClient(baseURL, token string) *FacturadorClient {
	return &FacturadorClient{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Token:   strings.TrimSpace(token),
		// Sin seguir redirecciones: un 307/308 reenviaría el cuerpo (claves, certificado) a otro servidor.
		HTTP: &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

// FacturadorError error devuelto por el facturador (o por la red). Message nunca contiene el token.
type FacturadorError struct {
	Status  int
	Message string
	// Code, CurrentConsumer y TransferRequested solo vienen en el 409 «ruc_assigned»: el RUC ya está
	// registrado con otro sistema en el facturador.
	Code              string
	CurrentConsumer   string
	TransferRequested bool
}

func (e *FacturadorError) Error() string { return e.Message }

// Transient: un error de red o 5xx se reintenta; un 4xx (datos rechazados) no.
func (e *FacturadorError) Transient() bool { return e.Status == 0 || e.Status >= 500 }

// FacturadorDocument lo que el ERP necesita del estado de un comprobante en el facturador.
type FacturadorDocument struct {
	UUID         string
	Status       string // queued|sending|sent|accepted|observed|rejected|error|retrying...
	Hash         string
	SunatCode    string
	SunatMessage string
	HasCDR       bool
	HasSignedXML bool
	ErrorType    string
	Retryable    bool
	RetryCount   int
}

// FinalStatus ¿el facturador ya dio veredicto?
func (d *FacturadorDocument) FinalStatus() bool {
	switch d.Status {
	case "accepted", "observed", "rejected":
		return true
	}
	return false
}

func (c *FacturadorClient) endpoint(path string) string {
	q := url.Values{"token": {c.Token}}
	return c.BaseURL + "/api/v1/fiscal" + path + "?" + q.Encode()
}

// do ejecuta la petición sin dejar nunca el token en los errores.
func (c *FacturadorClient) do(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	if c.BaseURL == "" || c.Token == "" {
		return nil, 0, &FacturadorError{Message: ErrEInvoiceNotConfigured.Error()}
	}
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, &FacturadorError{Message: "no se pudo preparar el comprobante: " + err.Error()}
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(path), rdr)
	if err != nil {
		return nil, 0, &FacturadorError{Message: "dirección del facturador inválida"}
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// url.Error incluye la URL (con el token): se descarta y se deja un mensaje limpio.
		var ue *url.Error
		if errors.As(err, &ue) && ue.Timeout() {
			return nil, 0, &FacturadorError{Message: "el facturador no respondió a tiempo"}
		}
		return nil, 0, &FacturadorError{Message: "no se pudo conectar con el facturador"}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return raw, resp.StatusCode, &FacturadorError{Status: resp.StatusCode, Message: "el facturador redirigió la petición: revise la dirección (¿usa https y la dirección exacta?)"}
	}
	if resp.StatusCode >= 400 {
		msg := facturadorErrorMessage(raw)
		switch resp.StatusCode {
		case http.StatusForbidden, http.StatusUnauthorized:
			if msg == "" || strings.Contains(strings.ToLower(msg), "token") {
				msg = "el facturador rechazó el token (revise el token en Ajustes)"
			}
		case http.StatusNotFound:
			if msg == "" {
				msg = "no encontrado en el facturador"
			}
		}
		if msg == "" {
			msg = fmt.Sprintf("el facturador respondió %d", resp.StatusCode)
		}
		fe := &FacturadorError{Status: resp.StatusCode, Message: msg}
		var extra struct {
			Code              string `json:"code"`
			CurrentConsumer   string `json:"current_consumer"`
			TransferRequested bool   `json:"transfer_requested"`
		}
		if json.Unmarshal(raw, &extra) == nil {
			fe.Code, fe.CurrentConsumer, fe.TransferRequested = extra.Code, extra.CurrentConsumer, extra.TransferRequested
		}
		return raw, resp.StatusCode, fe
	}
	return raw, resp.StatusCode, nil
}

func facturadorErrorMessage(raw []byte) string {
	var e struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &e) == nil {
		if e.Error != "" {
			return e.Error
		}
		return e.Message
	}
	return ""
}

// FacturadorEmitRequest cuerpo de POST /emit. TenantID/TenantSlug los impone el facturador según el token.
type FacturadorEmitRequest struct {
	SaleID         uint           `json:"sale_id"`
	RUC            string         `json:"ruc"`
	IdempotencyKey string         `json:"idempotency_key"`
	AutomaticSend  bool           `json:"automatic_send"`
	Document       map[string]any `json:"document"`
}

// Emit encola el comprobante. Devuelve el identificador del documento en el facturador.
func (c *FacturadorClient) Emit(ctx context.Context, req *FacturadorEmitRequest) (uuid, status string, err error) {
	raw, _, err := c.do(ctx, http.MethodPost, "/emit", req)
	if err != nil {
		return "", "", err
	}
	var out struct {
		UUID   string `json:"document_uuid"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.UUID == "" {
		return "", "", &FacturadorError{Message: "respuesta inesperada del facturador al enviar el comprobante"}
	}
	return out.UUID, out.Status, nil
}

// Document consulta el estado actual del comprobante.
func (c *FacturadorClient) Document(ctx context.Context, uuid string) (*FacturadorDocument, error) {
	raw, _, err := c.do(ctx, http.MethodGet, "/documents/"+url.PathEscape(uuid), nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Document struct {
			Status       string `json:"status"`
			Hash         string `json:"hash"`
			SunatCode    string `json:"sunat_code"`
			SunatMessage string `json:"sunat_message"`
			HasCDR       bool   `json:"has_cdr"`
			XMLSigned    string `json:"xml_signed_url"`
			ErrorType    string `json:"error_type"`
			Retryable    bool   `json:"retryable"`
			RetryCount   int    `json:"retry_count"`
		} `json:"document"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, &FacturadorError{Message: "respuesta inesperada del facturador al consultar el comprobante"}
	}
	d := out.Document
	return &FacturadorDocument{
		UUID: uuid, Status: d.Status, Hash: strings.TrimSpace(d.Hash), SunatCode: d.SunatCode,
		SunatMessage: d.SunatMessage, HasCDR: d.HasCDR, HasSignedXML: d.XMLSigned != "",
		ErrorType: d.ErrorType, Retryable: d.Retryable, RetryCount: d.RetryCount,
	}, nil
}

// Download baja un archivo del comprobante (signed_xml | cdr | xml). No se usa para el PDF: lo arma el ERP.
func (c *FacturadorClient) Download(ctx context.Context, uuid, kind string) ([]byte, error) {
	switch kind {
	case "signed_xml", "cdr", "xml", "unsigned_xml":
	default:
		return nil, &FacturadorError{Message: "tipo de archivo no permitido"}
	}
	raw, _, err := c.do(ctx, http.MethodGet, "/documents/"+url.PathEscape(uuid)+"/download/"+kind, nil)
	return raw, err
}

// Poll pide al facturador consultar de nuevo a SUNAT.
func (c *FacturadorClient) Poll(ctx context.Context, uuid string) error {
	_, _, err := c.do(ctx, http.MethodPost, "/documents/"+url.PathEscape(uuid)+"/poll", map[string]any{})
	return err
}

// Retry pide reenviar a SUNAT un comprobante que quedó en error transitorio.
func (c *FacturadorClient) Retry(ctx context.Context, uuid string) error {
	_, _, err := c.do(ctx, http.MethodPost, "/documents/"+url.PathEscape(uuid)+"/retry", map[string]any{})
	return err
}

// FacturadorCompanySync cuerpo de POST /company-sync (datos del emisor y su modo de envío).
type FacturadorCompanySync map[string]any

// CompanySync registra o actualiza al emisor en el facturador.
func (c *FacturadorClient) CompanySync(ctx context.Context, payload FacturadorCompanySync) error {
	_, _, err := c.do(ctx, http.MethodPost, "/company-sync", payload)
	return err
}

// TestConnection pide al facturador probar la conexión del emisor con su PSE/SUNAT.
func (c *FacturadorClient) TestConnection(ctx context.Context, ruc string) (status, message string, err error) {
	raw, _, err := c.do(ctx, http.MethodPost, "/test-connection", map[string]any{"ruc": ruc})
	if err != nil {
		return "", "", err
	}
	var out struct {
		Success *bool  `json:"success"`
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &out)
	if out.Success != nil && !*out.Success {
		msg := strings.TrimSpace(out.Message)
		if msg == "" {
			msg = "el facturador no pudo validar la conexión del emisor"
		}
		return "error", msg, errors.New(msg)
	}
	if out.Status == "" {
		out.Status = "connected"
	}
	return out.Status, out.Message, nil
}

// FacturadorConnection datos que entrega el facturador al canjear un código de enlace.
type FacturadorConnection struct {
	Token string
	Slug  string
	Name  string
}

// RedeemFacturadorCode canjea el código de enlace (que un administrador genera en el panel del facturador) por el
// token de este ERP. No lleva token: el código hace de credencial y sirve una sola vez. El token recibido nunca
// aparece en los errores.
func RedeemFacturadorCode(ctx context.Context, baseURL, code string, httpClient *http.Client) (*FacturadorConnection, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	code = strings.TrimSpace(code)
	if baseURL == "" {
		return nil, &FacturadorError{Message: "falta la dirección del facturador"}
	}
	if code == "" {
		return nil, &FacturadorError{Message: "falta el código de enlace"}
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	raw, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		return nil, &FacturadorError{Message: "código inválido"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/connect/redeem", bytes.NewReader(raw))
	if err != nil {
		return nil, &FacturadorError{Message: "dirección del facturador inválida"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && ue.Timeout() {
			return nil, &FacturadorError{Message: "el facturador no respondió a tiempo"}
		}
		return nil, &FacturadorError{Message: "no se pudo conectar con el facturador: revise la dirección"}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		msg := facturadorErrorMessage(body)
		switch resp.StatusCode {
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			msg = "esa dirección no es de un facturador compatible (¿está actualizado?)"
		case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			msg = "el facturador redirigió la petición: revise la dirección (¿usa https y la dirección exacta?)"
		}
		if msg == "" {
			msg = fmt.Sprintf("el facturador respondió %d", resp.StatusCode)
		}
		return nil, &FacturadorError{Status: resp.StatusCode, Message: msg}
	}
	var out struct {
		Token string `json:"token"`
		Slug  string `json:"slug"`
		Name  string `json:"name"`
	}
	if err := json.Unmarshal(body, &out); err != nil || strings.TrimSpace(out.Token) == "" {
		return nil, &FacturadorError{Message: "el facturador no entregó el token"}
	}
	return &FacturadorConnection{Token: strings.TrimSpace(out.Token), Slug: out.Slug, Name: out.Name}, nil
}
