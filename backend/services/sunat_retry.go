package services

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"time"
)

// Desde algunos servidores la conexión con SUNAT se corta o tarda de a ratos (visto en pruebas con ww1.sunat.gob.pe:
// la conexión segura no se completa y el siguiente intento sí entra). Insistir con una conexión nueva suele bastar.

const (
	sunatConnectTimeout  = 12 * time.Second // por intento: abrir la conexión y completar la conexión segura
	sunatConnectAttempts = 3
)

var sunatTransport = newSunatTransport()

func newSunatTransport() http.RoundTripper {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.DialContext = (&net.Dialer{Timeout: sunatConnectTimeout, KeepAlive: 30 * time.Second}).DialContext
	base.TLSHandshakeTimeout = sunatConnectTimeout
	return &reconnectTransport{base: base, attempts: sunatConnectAttempts}
}

// reconnectTransport reintenta solo si la petición NO llegó a salir (no hubo conexión). Por eso es seguro también para el
// envío de la clave SOL y para el enlace de ingreso de un solo uso: SUNAT no recibió nada.
type reconnectTransport struct {
	base     http.RoundTripper
	attempts int
}

func (t *reconnectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	hasBody := req.Body != nil && req.Body != http.NoBody
	for attempt := 1; ; attempt++ {
		var sent atomic.Bool
		trace := &httptrace.ClientTrace{WroteHeaders: func() { sent.Store(true) }}
		r := req.Clone(httptrace.WithClientTrace(req.Context(), trace))
		if attempt > 1 && hasBody {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			r.Body = body
		}
		resp, err := t.base.RoundTrip(r)
		if err == nil || sent.Load() || attempt >= t.attempts || req.Context().Err() != nil || (hasBody && req.GetBody == nil) {
			return resp, err
		}
		time.Sleep(time.Duration(attempt) * 300 * time.Millisecond)
	}
}

// netCause causa de un fallo de red en palabras fijas (sin direcciones ni identificadores).
func netCause(err error) string {
	var ne net.Error
	var oe *net.OpError
	switch {
	case strings.Contains(err.Error(), "TLS handshake timeout"):
		return "tiempo agotado en la conexión segura"
	case errors.As(err, &ne) && ne.Timeout():
		return "tiempo de espera agotado"
	case errors.As(err, &oe) && oe.Op == "dial":
		return "no se pudo abrir la conexión"
	}
	return "conexión cortada"
}
