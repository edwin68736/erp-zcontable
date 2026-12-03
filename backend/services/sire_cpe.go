package services

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Descarga de comprobantes electrónicos (PDF, XML y CDR) desde el servicio de consulta de comprobantes de SUNAT
// (Menú SOL → Comprobantes de pago → Consulta de comprobantes de pago). Es el mismo servicio que usa el portal: con la
// clave SOL de la empresa se abre el menú, SUNAT entrega un token y con él se pide cada archivo. El PDF lo genera SUNAT.
// Solo lectura. Se consulta de a un comprobante, con una pausa, para no saturar la sesión SOL.

const (
	cpeMenuCode     = "11.38.1.1.1"
	cpeConsultaBase = "https://api-cpe.sunat.gob.pe/v1/contribuyente/consultacpe/comprobantes/"
	// cpeMaxPerBatch comprobantes por tanda: una tanda dura ~10 minutos y SUNAT corta las sesiones largas o muy insistentes. La pantalla
	// (frontend/src/pages/tools/sire/sireCpeSelect.ts, CPE_BATCH) marca de a tantos y ofrece «siguientes» para continuar.
	cpeMaxPerBatch = 250
	cpeMaxZip      = 1000 // filas de un solo ZIP (la pantalla pide por partes)
	cpePause       = 700 * time.Millisecond
	cpeReopenEvery = 60 // se abre otra sesión SOL cada tantos comprobantes (el token no dura para siempre)
	cpeStaleAfter  = 45 * time.Minute

	// Los errores del servicio de SUNAT son intermitentes (el «There was an error processing your request» sale a veces con
	// comprobantes que otro día se bajan bien): se reintentan solos y nunca se dan por «SUNAT no lo tiene» a la primera.
	cpeMaxPasses    = 3 // vueltas por tanda: lo que falló por error temporal se vuelve a intentar al final, con una pausa
	cpeMaxAttempts  = 3 // veces seguidas sin entregar nada (con error temporal) tras las que se da por «SUNAT no lo entrega»
	cpeBreakerAfter = 6 // fallos temporales seguidos (ya reintentados) tras los que se hace una pausa larga con sesión nueva
	cpeBreakerTrips = 3 // pausas largas en una tanda antes de dejar el resto como «error temporal»
	cpeIssuerAfter  = 3 // comprobantes seguidos de un mismo emisor que fallan sin entregar nada tras los que se deja de insistir con él en la tanda
	cpeResumeWithin = 3 * time.Hour
	// cpeRequestTimeout lo que se espera la respuesta de un archivo: SUNAT lo entrega en un par de segundos. Si no responde, es un
	// error temporal que se reintenta (antes se esperaba hasta 60 s por intento, y una caída del servicio frenaba la cola horas).
	cpeRequestTimeout = 25 * time.Second

	cpeFileCodePDF = "01"
	cpeFileCodeXML = "02"
	cpeFileCodeCDR = "03"
)

// Tiempos de espera: se pueden reemplazar en pruebas.
var (
	cpePauseBetween = cpePause
	cpeRetryWaits   = []time.Duration{2 * time.Second, 6 * time.Second} // esperas entre los 3 intentos de un mismo archivo
	cpeBreakerPause = 90 * time.Second
	cpePassPause    = 45 * time.Second
)

// cpeActive empresas con una tanda corriendo ahora (para no dar por interrumpida una cola que sigue avanzando).
var cpeActive sync.Map

// cpeCancel empresas cuya descarga se pidió cancelar: la tanda lo ve entre un archivo y otro y se detiene.
var cpeCancel sync.Map

// Cancel detiene la descarga en curso de la empresa y devuelve cuántos comprobantes estaban en proceso. Si hay una tanda corriendo,
// ella misma limpia al verlo (termina la consulta que tenga en el aire, unos segundos); si no la hay (quedó huérfana), se limpia aquí.
func (s *SireCpeService) Cancel(companyID uint) int {
	var n int64
	database.DB.Model(&models.SireCpeFile{}).Where("company_id = ? AND status = ?", companyID, models.SireCpeProcessing).Count(&n)
	if n == 0 {
		return 0
	}
	if _, busy := cpeActive.Load(companyID); busy {
		cpeCancel.Store(companyID, true)
		return int(n)
	}
	s.cleanupCancelled(companyID)
	return int(n)
}

// cleanupCancelled deja la empresa sin comprobantes «en proceso»: los que no bajaron ningún archivo se quitan (vuelven a «pendiente»)
// y los que ya tenían algo quedan como listos con el aviso de lo que falta.
func (s *SireCpeService) cleanupCancelled(companyID uint) {
	database.DB.Where("company_id = ? AND status = ? AND has_pdf = ? AND has_xml = ? AND has_cdr = ?", companyID, models.SireCpeProcessing, false, false, false).
		Delete(&models.SireCpeFile{})
	database.DB.Model(&models.SireCpeFile{}).Where("company_id = ? AND status = ?", companyID, models.SireCpeProcessing).
		Updates(map[string]any{"status": models.SireCpeReady, "error_message": "Faltan archivos: la descarga se canceló.", "finished_at": time.Now()})
}

func cpeCancelled(companyID uint) bool {
	_, c := cpeCancel.Load(companyID)
	return c
}

// cpeSleep espera d, pero se despierta antes si se cancela la descarga (devuelve false en ese caso).
func cpeSleep(companyID uint, d time.Duration) bool {
	for left := d; left > 0; {
		step := time.Second
		if left < step {
			step = left
		}
		time.Sleep(step)
		left -= step
		if cpeCancelled(companyID) {
			return false
		}
	}
	return !cpeCancelled(companyID)
}

// CpeRef identifica un comprobante.
type CpeRef struct {
	Ruc    string `json:"ruc"` // RUC del emisor
	Tipo   string `json:"tipo"`
	Serie  string `json:"serie"`
	Numero string `json:"numero"`
	Libro  string `json:"libro,omitempty"`
	Period string `json:"period,omitempty"`
}

var (
	reCpeSerie  = regexp.MustCompile(`^[A-Z0-9]{4}$`)
	reDigits    = regexp.MustCompile(`^\d+$`)
	cpeTipoName = map[string]string{"01": "Factura", "03": "Boleta de venta", "07": "Nota de crédito", "08": "Nota de débito"}
)

// CpeTipoValido dice si el tipo es uno de los comprobantes electrónicos que SUNAT entrega.
func CpeTipoValido(t string) bool { _, ok := cpeTipoName[t]; return ok }

// Tipos de archivo que se pueden pedir.
var cpeKindCode = map[string]string{"pdf": cpeFileCodePDF, "xml": cpeFileCodeXML, "cdr": cpeFileCodeCDR}
var cpeKindOrder = []string{"pdf", "xml", "cdr"}

// NormalizeCpeKinds deja los tipos pedidos válidos y en orden (vacío = los tres).
func NormalizeCpeKinds(kinds []string) ([]string, error) {
	if len(kinds) == 0 {
		return append([]string{}, cpeKindOrder...), nil
	}
	set := map[string]bool{}
	for _, k := range kinds {
		k = strings.ToLower(strings.TrimSpace(k))
		if _, ok := cpeKindCode[k]; !ok {
			return nil, sireErr(SireErrInvalidParams, "Elija PDF, XML o CDR.", k)
		}
		set[k] = true
	}
	out := []string{}
	for _, k := range cpeKindOrder {
		if set[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

func cpeHas(r models.SireCpeFile, kind string) bool {
	switch kind {
	case "pdf":
		return r.HasPDF
	case "xml":
		return r.HasXML
	}
	return r.HasCDR
}

// cpeKey identifica un comprobante dentro de una propuesta.
func cpeKey(r CpeRef) string { return r.Ruc + "|" + r.Tipo + "|" + r.Serie + "|" + r.Numero }

// normalizeCpeRef limpia y valida el comprobante (tipo de 2 dígitos, serie en mayúsculas, número sin ceros a la izquierda).
func normalizeCpeRef(r CpeRef) (CpeRef, error) {
	r.Ruc, r.Serie = strings.TrimSpace(r.Ruc), strings.ToUpper(strings.TrimSpace(r.Serie))
	r.Tipo, r.Numero = strings.TrimSpace(r.Tipo), strings.TrimSpace(r.Numero)
	if len(r.Tipo) == 1 {
		r.Tipo = "0" + r.Tipo
	}
	bad := func(msg string) (CpeRef, error) {
		return r, sireErr(SireErrInvalidParams, msg, fmt.Sprintf("%s-%s-%s-%s", r.Ruc, r.Tipo, r.Serie, r.Numero))
	}
	if len(r.Ruc) != 11 || !reDigits.MatchString(r.Ruc) {
		return bad("El RUC del emisor debe tener 11 dígitos.")
	}
	if !CpeTipoValido(r.Tipo) {
		return bad("Solo se pueden bajar facturas (01), boletas (03), notas de crédito (07) y notas de débito (08).")
	}
	if !reCpeSerie.MatchString(r.Serie) {
		return bad("La serie debe tener 4 caracteres, por ejemplo F001 o E001.")
	}
	n := strings.TrimLeft(r.Numero, "0")
	if n == "" || len(n) > 8 || !reDigits.MatchString(n) {
		return bad("El número del comprobante no es válido.")
	}
	r.Numero = n
	return r, nil
}

// CpeStartResult lo que quedó registrado en una solicitud.
type CpeStartResult struct {
	Items   []models.SireCpeFile `json:"items"`
	Skipped int                  `json:"skipped"` // los que no son comprobantes electrónicos descargables (p. ej. recibos o notas de venta)
	Ready   int                  `json:"ready"`   // los que ya estaban bajados
}

var cpeCompanyLocks sync.Map // companyID → *sync.Mutex: una sola sesión SOL a la vez por empresa

func cpeLock(companyID uint) *sync.Mutex {
	m, _ := cpeCompanyLocks.LoadOrStore(companyID, &sync.Mutex{})
	return m.(*sync.Mutex)
}

type SireCpeService struct {
	sol    *SunatSolAccessService
	creds  *CompanyAccessCredentialService
	apiURL string
	// openFn abre la sesión SOL y devuelve el token del servicio (en pruebas se reemplaza).
	openFn func(companyID uint, allowed []uint, userID uint) (cpeSession, error)
}

// cpeSession lo mínimo que hace falta para pedir archivos.
type cpeSession interface {
	get(u string) (status int, body []byte, err error)
	close()
}

func NewSireCpeService() *SireCpeService {
	s := &SireCpeService{sol: NewSunatSolAccessService(), creds: NewCompanyAccessCredentialService(), apiURL: cpeConsultaBase}
	s.openFn = s.openSol
	return s
}

// InScope valida que la empresa esté en el alcance del usuario y devuelve su RUC.
func (s *SireCpeService) InScope(companyID uint, allowed []uint) (string, error) {
	row, err := s.creds.GetByCompanyID(companyID, allowed)
	if err != nil {
		return "", sireErr(SireErrOutOfScope, "No tiene acceso a esta empresa.", err.Error())
	}
	return strings.TrimSpace(row.RUC), nil
}

type solCpeSession struct {
	sess  *solMenuSession
	token string
}

func (c *solCpeSession) get(u string) (int, []byte, error) {
	resp, body, err := c.sess.doTimeout(cpeRequestTimeout, http.MethodGet, u, nil, "", map[string]string{"Authorization": "Bearer " + c.token, "Accept": "application/json"})
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}
func (c *solCpeSession) close() { c.sess.close() }

func (s *SireCpeService) openSol(companyID uint, allowed []uint, userID uint) (cpeSession, error) {
	res, err := s.sol.Generate(companyID, allowed, userID, sunatAccessTargetSunat)
	if err != nil {
		return nil, err
	}
	sess, err := openSolMenu(res.URL, 60*time.Second)
	if err != nil {
		return nil, err
	}
	r0, page, err := sess.execute(cpeMenuCode)
	if err != nil {
		sess.close()
		return nil, err
	}
	token := r0.Request.URL.Query().Get("token")
	if token == "" {
		sess.close()
		return nil, accessErr(SunatAccessUnexpected, "SUNAT no abrió la consulta de comprobantes (la empresa podría no tener acceso a ese servicio).",
			"CPE: sin token "+truncateStr(htmlText(sunatBodyToUTF8(page)), 200))
	}
	return &solCpeSession{sess: sess, token: token}, nil
}

// Start registra los comprobantes y los baja en segundo plano. Los que ya están bajados no se piden otra vez.
func (s *SireCpeService) Start(companyID uint, allowed []uint, userID uint, refs []CpeRef, kinds []string) (*CpeStartResult, error) {
	kinds, kerr := NormalizeCpeKinds(kinds)
	if kerr != nil {
		return nil, kerr
	}
	ruc, err := s.InScope(companyID, allowed)
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return nil, sireErr(SireErrInvalidParams, "No hay comprobantes para descargar.", "")
	}
	if len(refs) > cpeMaxPerBatch {
		return nil, sireErr(SireErrInvalidParams, fmt.Sprintf("El máximo es de %d comprobantes por vez.", cpeMaxPerBatch), strconv.Itoa(len(refs)))
	}
	s.expireStale(companyID)
	out := &CpeStartResult{Items: []models.SireCpeFile{}}
	seen := map[string]bool{}
	started := false
	for _, r := range refs {
		n, nerr := normalizeCpeRef(r)
		if nerr != nil {
			return nil, nerr
		}
		key := n.Ruc + n.Tipo + n.Serie + n.Numero
		if seen[key] {
			continue
		}
		seen[key] = true
		lado := "receptor"
		if n.Ruc == ruc {
			lado = "emisor"
		}
		row := models.SireCpeFile{CompanyID: companyID, Ruc: n.Ruc, Tipo: n.Tipo, Serie: n.Serie, Numero: n.Numero, Lado: lado,
			Libro: n.Libro, Period: n.Period, Status: models.SireCpeProcessing, RequestedBy: userID, Want: strings.Join(kinds, ",")}
		var cur models.SireCpeFile
		qerr := database.DB.Omit("pdf", "xml", "cdr").Where("company_id = ? AND ruc = ? AND tipo = ? AND serie = ? AND numero = ?",
			companyID, n.Ruc, n.Tipo, n.Serie, n.Numero).First(&cur).Error
		switch {
		case qerr == nil && cur.Status == models.SireCpeProcessing:
			out.Items = append(out.Items, cur)
			continue
		case qerr == nil:
			// Ya existe: solo se piden los archivos que faltan de los elegidos.
			want := kinds
			if cur.Status == models.SireCpeReady {
				want = nil
				for _, k := range kinds {
					if !cpeHas(cur, k) {
						want = append(want, k)
					}
				}
				if len(want) == 0 {
					out.Ready++
					out.Items = append(out.Items, cur)
					continue
				}
			}
			wantCSV := strings.Join(want, ",")
			database.DB.Model(&models.SireCpeFile{}).Where("id = ?", cur.ID).Updates(map[string]any{
				"status": models.SireCpeProcessing, "error_message": "", "finished_at": nil, "requested_by": userID, "lado": lado, "want": wantCSV})
			cur.Status, cur.ErrorMessage, cur.FinishedAt, cur.Want = models.SireCpeProcessing, "", nil, wantCSV
			out.Items = append(out.Items, cur)
			started = true
			continue
		}
		if err := database.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return nil, err
		}
		out.Items = append(out.Items, row)
		started = true
	}
	if started {
		go s.run(companyID, allowed, userID)
	}
	return out, nil
}

func (s *SireCpeService) expireStale(companyID uint) {
	if _, busy := cpeActive.Load(companyID); busy {
		return // la cola de esta empresa sigue avanzando: una tanda larga puede pasar de los 45 minutos
	}
	database.DB.Model(&models.SireCpeFile{}).
		Where("company_id = ? AND status = ? AND created_at < ?", companyID, models.SireCpeProcessing, time.Now().Add(-cpeStaleAfter)).
		Updates(map[string]any{"status": models.SireCpeFailed, "error_message": "La descarga se interrumpió antes de terminar. Vuelva a pedirla.", "finished_at": time.Now()})
}

// ResumePending retoma al arrancar el servidor las descargas que quedaron a medias (un reinicio o un despliegue cortaba la cola).
// Las que llevan demasiado tiempo se dan por interrumpidas.
func (s *SireCpeService) ResumePending() {
	database.DB.Model(&models.SireCpeFile{}).
		Where("status = ? AND created_at < ?", models.SireCpeProcessing, time.Now().Add(-cpeResumeWithin)).
		Updates(map[string]any{"status": models.SireCpeFailed, "error_message": "La descarga se interrumpió antes de terminar. Vuelva a pedirla.", "finished_at": time.Now()})
	var pend []models.SireCpeFile
	database.DB.Omit("pdf", "xml", "cdr").Where("status = ?", models.SireCpeProcessing).Order("id").Find(&pend)
	seen := map[uint]bool{}
	for _, r := range pend {
		if seen[r.CompanyID] {
			continue
		}
		seen[r.CompanyID] = true
		log.Printf("sire-cpe: se retoma la descarga pendiente de la empresa %d", r.CompanyID)
		go s.run(r.CompanyID, nil, r.RequestedBy)
	}
}

type cpeOutcome int

const (
	cpeGot       cpeOutcome = iota // llegó el archivo
	cpeAbsent                      // SUNAT dice que no lo tiene: no vale la pena insistir
	cpeTransient                   // error del servicio de SUNAT o de la conexión: se reintenta
)

// cpeFileResult lo que dejó pedir un archivo a SUNAT.
type cpeFileResult struct {
	data    []byte
	cdr     []byte // el CDR que SUNAT puso dentro del ZIP del XML, si vino
	outcome cpeOutcome
	msg     string
}

var errCpeToken = errors.New("sesión SOL vencida")

// cpeFile pide un archivo (01 PDF, 02 XML, 03 CDR) y lo devuelve ya sin el ZIP. El único error que devuelve es errCpeToken
// (la sesión venció: hay que abrir otra); lo demás se clasifica en el resultado.
func (s *SireCpeService) cpeFile(sess cpeSession, id string, code string) (cpeFileResult, error) {
	status, body, gerr := sess.get(s.apiURL + id + "/" + code)
	if gerr != nil {
		msg := "No se pudo conectar con SUNAT."
		var ae *SunatSolAccessError
		if errors.As(gerr, &ae) && ae.Message != "" {
			msg = ae.Message
		}
		return cpeFileResult{outcome: cpeTransient, msg: msg}, nil
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return cpeFileResult{}, errCpeToken
	}
	if status != http.StatusOK {
		o, msg := classifyCpeFailure(status, body)
		return cpeFileResult{outcome: o, msg: msg}, nil
	}
	var d struct {
		NomArchivo string `json:"nomArchivo"`
		ValArchivo string `json:"valArchivo"`
	}
	if json.Unmarshal(body, &d) != nil || d.ValArchivo == "" {
		return cpeFileResult{outcome: cpeTransient, msg: "SUNAT no entregó el archivo."}, nil
	}
	raw, derr := base64.StdEncoding.DecodeString(d.ValArchivo)
	if derr != nil {
		if raw, derr = base64.RawStdEncoding.DecodeString(d.ValArchivo); derr != nil {
			return cpeFileResult{outcome: cpeTransient, msg: "El archivo de SUNAT no se pudo decodificar."}, nil
		}
	}
	main, cdr := splitCpeZip(raw)
	if code == cpeFileCodeCDR && cdr != nil {
		main = cdr
	}
	if code != cpeFileCodeXML {
		cdr = nil
	}
	if len(main) == 0 {
		return cpeFileResult{outcome: cpeTransient, msg: "SUNAT no entregó el archivo."}, nil
	}
	return cpeFileResult{outcome: cpeGot, data: main, cdr: cdr}, nil
}

// classifyCpeFailure decide si una respuesta que no es un archivo es «no lo tiene» (definitivo) o un error temporal.
func classifyCpeFailure(status int, body []byte) (cpeOutcome, string) {
	msg := cpeErrorMessage(body, status)
	low := strings.ToLower(msg)
	switch {
	case status == http.StatusTooManyRequests || status == http.StatusRequestTimeout || status >= 500:
		return cpeTransient, msg
	case strings.Contains(low, "error processing your request"):
		return cpeTransient, msg
	case strings.Contains(low, "no hay resultados"), strings.Contains(low, "no existe"), strings.Contains(low, "not found"), status == http.StatusNotFound:
		return cpeAbsent, msg
	case status >= 400:
		return cpeAbsent, msg
	}
	return cpeTransient, msg
}

// splitCpeZip separa lo que trae el ZIP de SUNAT: el archivo principal y, si lo hay, el CDR (un XML cuyo nombre empieza con «R-»).
// Algo que no es un ZIP se devuelve tal cual como principal.
func splitCpeZip(raw []byte) (main, cdr []byte) {
	if len(raw) < 4 || raw[0] != 'P' || raw[1] != 'K' {
		return raw, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return raw, nil
	}
	var names []string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, oerr := f.Open()
		if oerr != nil {
			return raw, nil
		}
		b, rerr := io.ReadAll(io.LimitReader(rc, 64<<20))
		rc.Close()
		if rerr != nil {
			return raw, nil
		}
		names = append(names, f.Name)
		base := f.Name
		if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
			base = base[i+1:]
		}
		if strings.HasPrefix(strings.ToUpper(base), "R-") {
			if cdr == nil {
				cdr = b
			}
		} else if main == nil {
			main = b
		}
	}
	if len(names) > 1 {
		log.Printf("sire-cpe: el ZIP de SUNAT trae %d archivos: %s", len(names), strings.Join(names, ", "))
	}
	if main == nil {
		main = cdr
	}
	return main, cdr
}

// unzipFirst devuelve el archivo principal del ZIP (o los mismos bytes si no es un ZIP).
func unzipFirst(raw []byte) []byte {
	main, _ := splitCpeZip(raw)
	return main
}

// cpeErrorMessage el motivo que da SUNAT cuando no entrega el archivo.
func cpeErrorMessage(body []byte, status int) string {
	var e struct {
		Message string `json:"message"`
		Msg     string `json:"msg"`
		Errors  []struct {
			CodError string `json:"codError"`
			DesError string `json:"desError"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &e) == nil {
		if len(e.Errors) > 0 && e.Errors[0].DesError != "" {
			return truncateStr(e.Errors[0].DesError, 300)
		}
		if e.Msg != "" {
			return truncateStr(e.Msg, 300)
		}
		if e.Message != "" {
			return truncateStr(e.Message, 300)
		}
	}
	return fmt.Sprintf("SUNAT respondió HTTP %d.", status)
}

// run baja todo lo que está «en proceso» de la empresa, de a un comprobante, con una sola sesión SOL a la vez.
//
// Cada archivo (PDF, XML, CDR) se pide por separado y se reintenta solo ante un error temporal; uno que falle no frena a los
// demás. Los comprobantes que quedaron con error temporal se vuelven a intentar al final de la tanda (hasta cpeMaxPasses
// vueltas, con una pausa). Si SUNAT falla muchas veces seguidas se hace una pausa larga con sesión nueva, y si sigue así el resto
// queda como «error temporal» para reintentarlo después. Un error temporal nunca se guarda como «SUNAT no lo tiene».
func (s *SireCpeService) run(companyID uint, allowed []uint, userID uint) {
	mu := cpeLock(companyID)
	mu.Lock()
	defer mu.Unlock()
	cpeActive.Store(companyID, true)
	cpeCancel.Delete(companyID)
	defer func() {
		if cpeCancelled(companyID) { // se pidió cancelar: lo pendiente se limpia antes de soltar la empresa
			s.cleanupCancelled(companyID)
		}
		cpeCancel.Delete(companyID)
		cpeActive.Delete(companyID)
	}()

	ruc, err := s.InScope(companyID, allowed)
	if err != nil {
		return
	}
	var sess cpeSession
	closeSess := func() {
		if sess != nil {
			sess.close()
			sess = nil
		}
	}
	defer closeSess()
	served := 0
	failAll := func(msg string) {
		database.DB.Model(&models.SireCpeFile{}).Where("company_id = ? AND status = ?", companyID, models.SireCpeProcessing).
			Updates(map[string]any{"status": models.SireCpeFailed, "error_message": truncateStr(msg, 600), "finished_at": time.Now()})
	}
	// open abre (o reabre) la sesión SOL; si no se puede, deja lo pendiente como error y avisa con false.
	open := func() bool {
		closeSess()
		ns, oerr := s.openFn(companyID, allowed, userID)
		if oerr != nil {
			msg := "No se pudo entrar a SOL."
			var ae *SunatSolAccessError
			if errors.As(oerr, &ae) {
				msg = ae.Message
			}
			failAll(msg)
			return false
		}
		sess, served = ns, 0
		return true
	}

	skip := map[uint]bool{}  // comprobantes que esperan la siguiente vuelta
	again := map[uint]bool{} // los que tuvieron un error temporal en esta vuelta
	// absent los archivos que SUNAT ya dijo no tener (por comprobante): no se vuelven a pedir en las otras vueltas.
	absent := map[uint]map[string]string{}
	// Emisores que fallan siempre (p. ej. un banco cuyos comprobantes SUNAT no entrega): después de cpeIssuerAfter comprobantes
	// seguidos sin ningún archivo se pide una sola vez cada archivo, sin esperas, y no se confunde con una caída de SUNAT.
	issuerFails := map[string]int{}
	issuerOK := map[string]bool{}
	pass, streak, trips := 1, 0, 0
	for {
		var row models.SireCpeFile
		q := database.DB.Omit("pdf", "xml", "cdr").Where("company_id = ? AND status = ?", companyID, models.SireCpeProcessing)
		if len(skip) > 0 {
			ids := make([]uint, 0, len(skip))
			for id := range skip {
				ids = append(ids, id)
			}
			q = q.Where("id NOT IN ?", ids)
		}
		if err := q.Order("id").First(&row).Error; err != nil {
			if len(again) == 0 || pass >= cpeMaxPasses {
				return // no queda nada pendiente
			}
			pass++
			if !cpeSleep(companyID, cpePassPause) {
				return
			}
			closeSess() // la nueva vuelta entra con una sesión nueva
			for id := range again {
				delete(skip, id)
			}
			again = map[uint]bool{}
			continue
		}
		if cpeCancelled(companyID) {
			return
		}
		if sess == nil || served >= cpeReopenEvery {
			if !open() {
				return
			}
		}
		filtro := "2"
		if row.Ruc == ruc {
			filtro = "1"
		}
		id := fmt.Sprintf("%s-%s-%s-%s-%s", row.Ruc, row.Tipo, url.PathEscape(row.Serie), row.Numero, filtro)

		// Solo los archivos pedidos que aún no se tienen.
		wanted, _ := NormalizeCpeKinds(strings.Split(row.Want, ","))
		if row.Want == "" {
			wanted = cpeKindOrder
		}
		var kinds []string
		for _, k := range wanted {
			if _, no := absent[row.ID][k]; !cpeHas(row, k) && !no {
				kinds = append(kinds, k)
			}
		}

		aborted := false
		lowEffort := !issuerOK[row.Ruc] && issuerFails[row.Ruc] >= cpeIssuerAfter
		// fetch pide un archivo con hasta 1+len(cpeRetryWaits) intentos; si la sesión venció abre otra.
		fetch := func(kind string) cpeFileResult {
			code := cpeKindCode[kind]
			for attempt := 0; ; attempt++ {
				res, ferr := s.cpeFile(sess, id, code)
				if errors.Is(ferr, errCpeToken) { // el token venció: se abre otra sesión y se reintenta este archivo
					if !open() {
						aborted = true
						return cpeFileResult{outcome: cpeTransient, msg: "No se pudo entrar a SOL."}
					}
					res, ferr = s.cpeFile(sess, id, code)
					if ferr != nil {
						res = cpeFileResult{outcome: cpeTransient, msg: "SUNAT rechazó la sesión de consulta (no autorizado)."}
					}
				}
				if res.outcome != cpeTransient || lowEffort || attempt >= len(cpeRetryWaits) || cpeCancelled(companyID) {
					return res
				}
				time.Sleep(cpeRetryWaits[attempt])
			}
		}

		files := map[string][]byte{}
		cancelled := false
		var absentMsg, transMsg string
		transient := false
		for _, kind := range kinds {
			if _, got := files[kind]; got { // el CDR ya llegó dentro del ZIP del XML
				continue
			}
			if cpeCancelled(companyID) {
				cancelled = true
				break
			}
			res := fetch(kind)
			if aborted {
				return
			}
			switch res.outcome {
			case cpeGot:
				files[kind] = res.data
				streak = 0
				if kind == "xml" && len(res.cdr) > 0 && !row.HasCDR {
					files["cdr"] = res.cdr
				}
			case cpeAbsent:
				if absent[row.ID] == nil {
					absent[row.ID] = map[string]string{}
				}
				absent[row.ID][kind] = res.msg
				streak = 0 // SUNAT sí respondió: el servicio está bien
			default:
				transient = true
				transMsg = res.msg
			}
			time.Sleep(cpePauseBetween)
		}
		if cancelled || cpeCancelled(companyID) { // se canceló: se guarda lo que ya llegó de este comprobante y se sale
			if len(files) > 0 {
				keep := map[string]any{}
				for kind, data := range files {
					keep[kind] = data
					keep["has_"+kind] = true
				}
				database.DB.Model(&models.SireCpeFile{}).Where("id = ?", row.ID).Updates(keep)
			}
			return
		}
		served++
		switch {
		case len(files) > 0:
			issuerOK[row.Ruc], issuerFails[row.Ruc] = true, 0
		case transient && !row.HasPDF && !row.HasXML && !row.HasCDR && !lowEffort:
			issuerFails[row.Ruc]++
			streak++ // un comprobante más seguido sin entregar nada por error temporal
		}

		upd := map[string]any{}
		for kind, data := range files {
			upd[kind] = data
			upd["has_"+kind] = true
		}
		hasAny := row.HasPDF || row.HasXML || row.HasCDR || len(files) > 0
		for _, k := range cpeKindOrder { // el motivo que dio SUNAT (en esta vuelta o en una anterior)
			if m, no := absent[row.ID][k]; no {
				absentMsg = m
			}
		}
		missingAbsent := absentMsg != ""
		if transient && pass < cpeMaxPasses {
			// Lo que llegó se guarda; el comprobante sigue «en proceso» hasta la siguiente vuelta.
			upd["error_message"] = truncateStr("Reintentando: "+transMsg, 600)
			skip[row.ID], again[row.ID] = true, true
		} else {
			upd["finished_at"] = time.Now()
			switch {
			case !transient && !hasAny:
				if absentMsg == "" {
					absentMsg = "SUNAT no tiene archivos de este comprobante."
				}
				upd["status"], upd["error_message"] = models.SireCpeMissing, truncateStr(absentMsg, 600)
			case !transient:
				upd["status"], upd["error_message"] = models.SireCpeReady, ""
				if missingAbsent {
					upd["error_message"] = truncateStr("Faltan archivos: "+absentMsg, 600)
				}
			case hasAny:
				upd["status"] = models.SireCpeReady
				upd["error_message"] = truncateStr("Faltan archivos: "+transMsg+" (error temporal de SUNAT: vuelva a pedirlos).", 600)
			default:
				attempts := row.Attempts + 1
				upd["attempts"] = attempts
				if attempts >= cpeMaxAttempts {
					upd["status"] = models.SireCpeMissing
					upd["error_message"] = truncateStr(fmt.Sprintf("SUNAT no lo entregó tras %d intentos: %s", attempts, transMsg), 600)
				} else {
					upd["status"] = models.SireCpeFailed
					upd["error_message"] = truncateStr("Error temporal de SUNAT: "+transMsg+" Se puede reintentar.", 600)
				}
			}
			if len(files) > 0 {
				upd["attempts"] = 0
			}
		}
		database.DB.Model(&models.SireCpeFile{}).Where("id = ?", row.ID).Updates(upd)
		if !(transient && pass < cpeMaxPasses) {
			delete(absent, row.ID)
		}

		// Muchos fallos temporales seguidos: SUNAT no está bien ahora. Pausa larga con sesión nueva; si sigue igual, se deja el resto.
		if streak >= cpeBreakerAfter {
			trips++
			if trips >= cpeBreakerTrips {
				failAll("SUNAT no está respondiendo bien en este momento. Vuelva a intentarlo en unos minutos.")
				return
			}
			if !cpeSleep(companyID, cpeBreakerPause) {
				return
			}
			if !open() {
				return
			}
			streak = 0
		}
	}
}

// List comprobantes de la empresa (lo más reciente primero); libro/period vacíos = todos.
func (s *SireCpeService) List(companyID uint, libro, period string) ([]models.SireCpeFile, error) {
	s.expireStale(companyID)
	q := database.DB.Omit("pdf", "xml", "cdr").Where("company_id = ?", companyID)
	if l := strings.ToLower(strings.TrimSpace(libro)); l != "" {
		q = q.Where("libro = ?", l)
	}
	if p := strings.TrimSpace(period); p != "" {
		q = q.Where("period = ?", p)
	}
	var rows []models.SireCpeFile
	if err := q.Order("id DESC").Limit(1000).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// File devuelve un archivo del comprobante (kind: pdf, xml o cdr), su nombre y su tipo de contenido.
func (s *SireCpeService) File(companyID, id uint, kind string) ([]byte, string, string, error) {
	var row models.SireCpeFile
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&row).Error; err != nil {
		return nil, "", "", sireErr(SireErrInvalidParams, "No se encontró ese comprobante.", fmt.Sprint(id))
	}
	data, name, ctype := cpeRowFile(row, kind)
	if len(data) == 0 {
		return nil, "", "", sireErr(SireErrInvalidParams, "Ese comprobante no tiene ese archivo.", kind)
	}
	return data, name, ctype, nil
}

func cpeBaseName(r models.SireCpeFile) string {
	return fmt.Sprintf("%s-%s-%s-%08s", r.Ruc, r.Tipo, r.Serie, r.Numero)
}

func cpeRowFile(r models.SireCpeFile, kind string) (data []byte, name, ctype string) {
	base := cpeBaseName(r)
	switch strings.ToLower(kind) {
	case "pdf":
		return r.PDF, base + ".pdf", "application/pdf"
	case "xml":
		return r.XML, base + ".xml", "application/xml"
	case "cdr":
		return r.CDR, "R-" + base + ".xml", "application/xml"
	}
	return nil, "", ""
}

// cpeStatusText el estado de un comprobante en palabras, para el resumen del ZIP.
func cpeStatusText(r models.SireCpeFile) string {
	switch r.Status {
	case models.SireCpeReady:
		if r.HasPDF && r.HasXML && r.HasCDR {
			return "Completo"
		}
		return "Parcial"
	case models.SireCpeMissing:
		return "SUNAT no lo entrega"
	case models.SireCpeFailed:
		return "Error temporal: reintentar"
	}
	return "Descargando"
}

func cpeYesNo(b bool) string {
	if b {
		return "Sí"
	}
	return "No"
}

// Zip arma un ZIP con los archivos de los comprobantes pedidos (ids vacíos = todos los listos del libro/periodo) y un
// resumen.csv con el estado de cada uno y lo que le falta.
func (s *SireCpeService) Zip(companyID uint, ids []uint, libro, period string, kinds []string) ([]byte, int, error) {
	kinds, kerr := NormalizeCpeKinds(kinds)
	if kerr != nil {
		return nil, 0, kerr
	}
	filter := func(q *gorm.DB) *gorm.DB {
		if len(ids) > 0 {
			q = q.Where("id IN ?", ids)
		}
		if l := strings.ToLower(strings.TrimSpace(libro)); l != "" {
			q = q.Where("libro = ?", l)
		}
		if p := strings.TrimSpace(period); p != "" {
			q = q.Where("period = ?", p)
		}
		return q
	}
	var rows []models.SireCpeFile
	if err := filter(database.DB.Where("company_id = ? AND status = ?", companyID, models.SireCpeReady)).Order("id").Limit(cpeMaxZip).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return nil, 0, sireErr(SireErrInvalidParams, "No hay comprobantes descargados para empaquetar.", "")
	}
	var all []models.SireCpeFile
	if err := filter(database.DB.Omit("pdf", "xml", "cdr").Where("company_id = ?", companyID)).Order("id").Limit(cpeMaxZip).Find(&all).Error; err != nil {
		return nil, 0, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, r := range rows {
		for _, kind := range kinds {
			data, name, _ := cpeRowFile(r, kind)
			if len(data) == 0 {
				continue
			}
			w, err := zw.Create(name)
			if err != nil {
				return nil, 0, err
			}
			if _, err := w.Write(data); err != nil {
				return nil, 0, err
			}
		}
	}
	if w, err := zw.Create("resumen.csv"); err == nil {
		_, _ = w.Write([]byte("\xEF\xBB\xBF")) // para que Excel lea bien las tildes
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"RUC emisor", "Tipo", "Serie", "Número", "Estado", "PDF", "XML", "CDR", "Detalle"})
		sort.SliceStable(all, func(i, j int) bool { return all[i].ID < all[j].ID })
		for _, r := range all {
			_ = cw.Write([]string{r.Ruc, r.Tipo, r.Serie, r.Numero, cpeStatusText(r), cpeYesNo(r.HasPDF), cpeYesNo(r.HasXML), cpeYesNo(r.HasCDR), r.ErrorMessage})
		}
		cw.Flush()
	}
	if err := zw.Close(); err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), len(rows), nil
}

// Delete quita un comprobante guardado.
func (s *SireCpeService) Delete(companyID, id uint) error {
	res := database.DB.Where("id = ? AND company_id = ?", id, companyID).Delete(&models.SireCpeFile{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return sireErr(SireErrInvalidParams, "No se encontró ese comprobante.", fmt.Sprint(id))
	}
	return nil
}

// CpeLine una fila de la propuesta del SIRE que se puede bajar, con lo que ya se tiene de ella.
type CpeLine struct {
	CpeRef
	Fecha  string `json:"fecha,omitempty"`  // fecha de emisión tal como viene en la propuesta
	Nombre string `json:"nombre,omitempty"` // razón social de la contraparte
	Total  string `json:"total,omitempty"`
	Status string `json:"status,omitempty"` // estado de su descarga, si ya se pidió
	HasPDF bool   `json:"has_pdf"`
	HasXML bool   `json:"has_xml"`
	HasCDR bool   `json:"has_cdr"`
	// De la última tanda pedida: id del comprobante guardado (para bajar sus archivos), qué archivos se pidieron y por qué falló.
	ID           uint   `json:"id,omitempty"`
	Want         string `json:"want,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

// PropuestaLines lee el Excel de una consulta SIRE lista y arma la lista de comprobantes descargables, con el estado de
// lo ya descargado. Devuelve además cuántas filas se dejaron fuera (recibos, notas de venta, boletas por rango, etc.).
func (s *SireCpeService) PropuestaLines(companyID, downloadID uint, ruc string) ([]CpeLine, int, error) {
	var dl models.SireDownload
	if err := database.DB.Where("id = ? AND company_id = ?", downloadID, companyID).First(&dl).Error; err != nil {
		return nil, 0, sireErr(SireErrInvalidParams, "No se encontró esa consulta del SIRE.", fmt.Sprint(downloadID))
	}
	if dl.Status != models.SireDownloadReady || len(dl.Data) == 0 {
		return nil, 0, sireErr(SireErrInvalidParams, "Esa consulta del SIRE no tiene una propuesta lista.", dl.Status)
	}
	lines, skipped, err := cpeLinesFromExcel(dl.Data, dl.Libro, dl.Period, ruc)
	if err != nil {
		return nil, skipped, err
	}
	var have []models.SireCpeFile
	database.DB.Omit("pdf", "xml", "cdr").Where("company_id = ?", companyID).Find(&have)
	byKey := map[string]models.SireCpeFile{}
	for _, h := range have {
		byKey[h.Ruc+"|"+h.Tipo+"|"+h.Serie+"|"+h.Numero] = h
	}
	for i := range lines {
		if h, ok := byKey[cpeKey(lines[i].CpeRef)]; ok {
			lines[i].Status, lines[i].HasPDF, lines[i].HasXML, lines[i].HasCDR = h.Status, h.HasPDF, h.HasXML, h.HasCDR
			lines[i].ID, lines[i].Want, lines[i].ErrorMessage = h.ID, h.Want, h.ErrorMessage
		}
	}
	return lines, skipped, nil
}

// RefsFromDownload los comprobantes de una propuesta lista; si se indican `keys` («ruc|tipo|serie|número»), solo esos.
func (s *SireCpeService) RefsFromDownload(companyID, downloadID uint, ruc string, keys []string) ([]CpeRef, int, error) {
	lines, skipped, err := s.PropuestaLines(companyID, downloadID, ruc)
	if err != nil {
		return nil, skipped, err
	}
	pick := map[string]bool{}
	for _, k := range keys {
		pick[strings.TrimSpace(k)] = true
	}
	refs := make([]CpeRef, 0, len(lines))
	for _, l := range lines {
		if len(pick) == 0 || pick[cpeKey(l.CpeRef)] {
			refs = append(refs, l.CpeRef)
		}
	}
	if len(refs) == 0 {
		return nil, skipped, sireErr(SireErrInvalidParams, "Elija al menos un comprobante.", "")
	}
	return refs, skipped, nil
}

func cpeLinesFromExcel(xlsx []byte, libro, period, ownRuc string) ([]CpeLine, int, error) {
	f, err := excelize.OpenReader(bytes.NewReader(xlsx))
	if err != nil {
		return nil, 0, sireErr(SireErrUnexpected, "No se pudo leer la propuesta guardada.", err.Error())
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil || len(rows) < 2 {
		return nil, 0, sireErr(SireErrInvalidParams, "La propuesta no tiene comprobantes.", "")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.ToLower(strings.Join(strings.Fields(h), " "))] = i
	}
	need := func(names ...string) int {
		for _, n := range names {
			if i, ok := col[n]; ok {
				return i
			}
		}
		return -1
	}
	nameCol := -1
	for h, i := range col { // «Apellidos Nombres/ Razón Social» de la contraparte
		if strings.HasPrefix(h, "apellidos nombres") {
			nameCol = i
		}
	}
	cTipo := need("tipo cp/doc.", "tipo cp/doc")
	cSerie := need("serie del cdp")
	cNum := need("nro cp o doc. nro inicial (rango)", "nro cp o doc. nro inicial")
	cFin := need("nro final (rango)")
	cDoc := need("nro doc identidad")
	cTDoc := need("tipo doc identidad")
	cFecha := need("fecha de emisión", "fecha de emision")
	cTotal := need("total cp")
	if cTipo < 0 || cSerie < 0 || cNum < 0 {
		return nil, 0, sireErr(SireErrUnexpected, "La propuesta no trae las columnas de tipo, serie y número.", "")
	}
	cell := func(r []string, i int) string {
		if i < 0 || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i])
	}
	var lines []CpeLine
	skipped := 0
	for _, r := range rows[1:] {
		tipo := cell(r, cTipo)
		if len(tipo) == 1 {
			tipo = "0" + tipo
		}
		fin := strings.TrimLeft(cell(r, cFin), "0")
		num := strings.TrimLeft(cell(r, cNum), "0")
		if !CpeTipoValido(tipo) || (fin != "" && fin != num) { // rangos de boletas: no son un comprobante individual
			skipped++
			continue
		}
		emisor := ownRuc
		if libro == sireLibroCompras {
			emisor = cell(r, cDoc)
			if t := cell(r, cTDoc); t != "" && t != "6" { // el emisor debe tener RUC
				skipped++
				continue
			}
		}
		ref := CpeRef{Ruc: emisor, Tipo: tipo, Serie: cell(r, cSerie), Numero: num, Libro: libro, Period: period}
		n, nerr := normalizeCpeRef(ref)
		if nerr != nil {
			skipped++
			continue
		}
		lines = append(lines, CpeLine{CpeRef: n, Fecha: cell(r, cFecha), Nombre: cell(r, nameCol), Total: cell(r, cTotal)})
	}
	if len(lines) == 0 {
		return nil, skipped, sireErr(SireErrInvalidParams, "La propuesta no tiene facturas, boletas ni notas descargables.", "")
	}
	return lines, skipped, nil
}
