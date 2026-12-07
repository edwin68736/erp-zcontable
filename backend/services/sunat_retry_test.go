package services

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"testing"

	"miappfiber/models"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Si no hubo conexión se insiste (con el mismo cuerpo); si la petición ya salió, no se repite (podría ser la clave SOL).
func TestSunatReintentaSoloSiLaPeticionNoSalio(t *testing.T) {
	for _, caso := range []struct {
		nombre  string
		salio   bool
		fallos  int
		llamada int
		ok      bool
	}{
		{"sin conexión una vez", false, 1, 2, true},
		{"sin conexión siempre", false, 9, sunatConnectAttempts, false},
		{"la petición ya salió", true, 1, 1, false},
	} {
		calls := 0
		tr := &reconnectTransport{attempts: sunatConnectAttempts, base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			body, _ := io.ReadAll(r.Body)
			if string(body) != "clave=x" {
				t.Fatalf("%s: cuerpo del intento %d = %q", caso.nombre, calls, body)
			}
			if caso.salio {
				httptrace.ContextClientTrace(r.Context()).WroteHeaders()
			}
			if calls <= caso.fallos {
				return nil, errors.New("net/http: TLS handshake timeout")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		})}
		req, _ := http.NewRequest(http.MethodPost, "https://sunat.invalid/x", strings.NewReader("clave=x"))
		_, err := tr.RoundTrip(req)
		if calls != caso.llamada || (err == nil) != caso.ok {
			t.Errorf("%s: %d llamadas, err=%v", caso.nombre, calls, err)
		}
	}
}

func TestBuzon_ReintentaElVisorYSiNoPuedeDiceElPaso(t *testing.T) {
	f := newFakeSol(t)
	f.notis = [][]string{{solRow(1, 2, "Notificación A", 0, 0, "00")}}
	f.visorFails = 2
	svc, db := buzonTestService(t, f)
	id := buzonCompany(t, db, "20111111111", "USER", "clave")

	st, err := svc.SyncCompany(id, nil, BuzonSourceManual, 1, false)
	if err != nil || st.Status != models.SunatBuzonStatusOK || st.Notificaciones != 1 {
		t.Fatalf("debe entrar al reintentar: %+v %v", st, err)
	}

	f.visorFails = 100
	st, err = svc.SyncCompany(id, nil, BuzonSourceManual, 1, false)
	if err == nil || st.Status != models.SunatBuzonStatusError || !strings.Contains(st.ErrorMessage, "al abrir el buzón") {
		t.Fatalf("debe decir en qué paso falló: %+v %v", st, err)
	}
}
