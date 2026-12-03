package services

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"github.com/xuri/excelize/v2"
)

// fakeCpeConsulta responde como el servicio de comprobantes de SUNAT: GET {ruc-tipo-serie-numero-filtro}/{archivo}.
type fakeCpeConsulta struct {
	mu      sync.Mutex
	calls   []string
	closed  bool
	respond func(path string) (int, []byte)
}

func (f *fakeCpeConsulta) get(u string) (int, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(u, cpeConsultaBase)
	f.calls = append(f.calls, p)
	st, b := f.respond(p)
	return st, b, nil
}
func (f *fakeCpeConsulta) close() { f.mu.Lock(); f.closed = true; f.mu.Unlock() }

func cpeZipJSON(t *testing.T, name, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	fw, _ := w.Create(name)
	_, _ = fw.Write([]byte(content))
	_ = w.Close()
	return []byte(`{"nomArchivo":"x.zip","valArchivo":"` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"}`)
}

func cpeSetup(t *testing.T, sess *fakeCpeConsulta) (*SireCpeService, uint) {
	t.Helper()
	db := setupCompanyRucTestDB(t)
	if err := db.AutoMigrate(&models.CompanyAccessCredential{}, &models.CompanyAccessLog{}, &models.SireDownload{}, &models.SireCpeFile{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	old, oldWaits, oldBreaker, oldPass := cpePauseBetween, cpeRetryWaits, cpeBreakerPause, cpePassPause
	cpePauseBetween = time.Millisecond
	cpeRetryWaits = []time.Duration{time.Millisecond, time.Millisecond}
	cpeBreakerPause, cpePassPause = time.Millisecond, time.Millisecond
	t.Cleanup(func() { cpePauseBetween, cpeRetryWaits, cpeBreakerPause, cpePassPause = old, oldWaits, oldBreaker, oldPass })
	co := models.Company{RUC: "20123456789", BusinessName: "Empresa SAC", Status: "activo", ClientType: models.CompanyClientTypeEstudio}
	if err := db.Create(&co).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewSireCpeService()
	svc.openFn = func(uint, []uint, uint) (cpeSession, error) { return sess, nil }
	return svc, co.ID
}

func cpeWait(t *testing.T, companyID uint) []models.SireCpeFile {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var n int64
		database.DB.Model(&models.SireCpeFile{}).Where("company_id = ? AND status = ?", companyID, models.SireCpeProcessing).Count(&n)
		if n == 0 {
			var rows []models.SireCpeFile
			database.DB.Where("company_id = ?", companyID).Order("id").Find(&rows)
			return rows
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("la descarga no terminó")
	return nil
}

func TestCpe_NormalizaYValida(t *testing.T) {
	r, err := normalizeCpeRef(CpeRef{Ruc: " 20610043098 ", Tipo: "1", Serie: "ff01", Numero: "00000060"})
	if err != nil || r.Tipo != "01" || r.Serie != "FF01" || r.Numero != "60" {
		t.Fatalf("normalizar: %+v %v", r, err)
	}
	for _, bad := range []CpeRef{
		{Ruc: "123", Tipo: "01", Serie: "F001", Numero: "1"},
		{Ruc: "20610043098", Tipo: "12", Serie: "F001", Numero: "1"},
		{Ruc: "20610043098", Tipo: "01", Serie: "F1", Numero: "1"},
		{Ruc: "20610043098", Tipo: "01", Serie: "F001", Numero: "0"},
		{Ruc: "20610043098", Tipo: "01", Serie: "F001", Numero: "12a"},
	} {
		if _, err := normalizeCpeRef(bad); err == nil {
			t.Errorf("debía rechazar %+v", bad)
		}
	}
}

func TestCpe_BajaLosTresArchivos(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) {
		switch {
		case strings.HasSuffix(p, "/01"):
			return 200, cpeZipJSON(t, "a.pdf", "%PDF-1.4 fake")
		case strings.HasSuffix(p, "/02"):
			return 200, cpeZipJSON(t, "a.xml", "<Invoice/>")
		default:
			return 200, cpeZipJSON(t, "R-a.xml", "<ApplicationResponse/>")
		}
	}}
	svc, cid := cpeSetup(t, sess)
	// Una factura emitida por la propia empresa (filtro 1) y una recibida de otro RUC (filtro 2).
	res, err := svc.Start(cid, nil, 1, []CpeRef{
		{Ruc: "20123456789", Tipo: "01", Serie: "FF01", Numero: "00000060"},
		{Ruc: "20604778191", Tipo: "1", Serie: "E001", Numero: "517"},
	}, nil)
	if err != nil || len(res.Items) != 2 {
		t.Fatalf("Start: %v %+v", err, res)
	}
	rows := cpeWait(t, cid)
	if len(rows) != 2 {
		t.Fatalf("filas: %d", len(rows))
	}
	for _, r := range rows {
		if r.Status != models.SireCpeReady || !r.HasPDF || !r.HasXML || !r.HasCDR {
			t.Fatalf("estado: %+v", r)
		}
	}
	if string(rows[0].PDF) != "%PDF-1.4 fake" || string(rows[0].XML) != "<Invoice/>" || string(rows[0].CDR) != "<ApplicationResponse/>" {
		t.Errorf("contenido sin descomprimir mal: %q %q %q", rows[0].PDF, rows[0].XML, rows[0].CDR)
	}
	if rows[0].Lado != "emisor" || rows[1].Lado != "receptor" {
		t.Errorf("lados: %s %s", rows[0].Lado, rows[1].Lado)
	}
	joined := strings.Join(sess.calls, " ")
	for _, want := range []string{"20123456789-01-FF01-60-1/01", "20604778191-01-E001-517-2/03"} {
		if !strings.Contains(joined, want) {
			t.Errorf("falta el pedido %s en %s", want, joined)
		}
	}
	if !sess.closed {
		t.Error("la sesión SOL debe cerrarse al terminar")
	}

	// Lo que ya está bajado no se vuelve a pedir.
	n := len(sess.calls)
	res2, err := svc.Start(cid, nil, 1, []CpeRef{{Ruc: "20123456789", Tipo: "01", Serie: "FF01", Numero: "60"}}, nil)
	if err != nil || res2.Ready != 1 {
		t.Fatalf("segunda vez: %v %+v", err, res2)
	}
	time.Sleep(50 * time.Millisecond)
	if len(sess.calls) != n {
		t.Errorf("no debía consultar otra vez: %d → %d", n, len(sess.calls))
	}

	// ZIP con los tres archivos de cada comprobante.
	zdata, count, err := svc.Zip(cid, nil, "", "", nil)
	if err != nil || count != 2 {
		t.Fatalf("Zip: %v %d", err, count)
	}
	zr, _ := zip.NewReader(bytes.NewReader(zdata), int64(len(zdata)))
	if len(zr.File) != 7 { // 3 archivos por comprobante + resumen.csv
		t.Errorf("el ZIP trae %d archivos, quiero 7", len(zr.File))
	}
	if _, name, _, ferr := svc.File(cid, rows[0].ID, "cdr"); ferr != nil || name != "R-20123456789-01-FF01-00000060.xml" {
		t.Errorf("nombre del CDR: %q %v", name, ferr)
	}
}

func TestCpe_SinArchivosYReintento(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) {
		return 422, []byte(`{"cod":"422","errors":[{"codError":"113","desError":"El comprobante no existe"}]}`)
	}}
	svc, cid := cpeSetup(t, sess)
	if _, err := svc.Start(cid, nil, 1, []CpeRef{{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "9"}}, nil); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	if rows[0].Status != models.SireCpeMissing || !strings.Contains(rows[0].ErrorMessage, "no existe") {
		t.Fatalf("sin_cpe esperado: %+v", rows[0])
	}
	// Pedirlo de nuevo lo reintenta (ahora sí existe).
	sess.mu.Lock()
	sess.respond = func(p string) (int, []byte) { return 200, cpeZipJSON(t, "a.xml", "<Invoice/>") }
	sess.mu.Unlock()
	if _, err := svc.Start(cid, nil, 1, []CpeRef{{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "9"}}, nil); err != nil {
		t.Fatal(err)
	}
	rows = cpeWait(t, cid)
	if len(rows) != 1 || rows[0].Status != models.SireCpeReady || !rows[0].HasXML {
		t.Fatalf("reintento: %+v", rows)
	}
}

func TestCpe_TokenVencidoAbreOtraSesion(t *testing.T) {
	first := true
	opens := 0
	sess := &fakeCpeConsulta{}
	sess.respond = func(p string) (int, []byte) {
		if first {
			first = false
			return 401, []byte(`{}`)
		}
		return 200, cpeZipJSON(t, "a.xml", "<Invoice/>")
	}
	svc, cid := cpeSetup(t, sess)
	svc.openFn = func(uint, []uint, uint) (cpeSession, error) { opens++; return sess, nil }
	if _, err := svc.Start(cid, nil, 1, []CpeRef{{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "9"}}, nil); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	if rows[0].Status != models.SireCpeReady || opens != 2 {
		t.Fatalf("token vencido: estado %s, sesiones abiertas %d", rows[0].Status, opens)
	}
}

func TestCpe_FallaAlEntrarASOL(t *testing.T) {
	svc, cid := cpeSetup(t, &fakeCpeConsulta{})
	svc.openFn = func(uint, []uint, uint) (cpeSession, error) {
		return nil, accessErr(SunatAccessUnavailable, "No se pudo conectar con SUNAT. Intente de nuevo en unos minutos.", "x")
	}
	if _, err := svc.Start(cid, nil, 1, []CpeRef{{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "9"}}, nil); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	if rows[0].Status != models.SireCpeFailed || !strings.Contains(rows[0].ErrorMessage, "No se pudo conectar") {
		t.Fatalf("error esperado: %+v", rows[0])
	}
	if rows[0].FinishedAt == nil {
		t.Error("debe quedar con fecha de fin")
	}
}

func TestCpe_RefsDesdeExcelDeCompras(t *testing.T) {
	cols := []string{"Ruc", "Tipo CP/Doc.", "Serie del CDP", "Nro CP o Doc. Nro Inicial (Rango)", "Nro Final (Rango)", "Tipo Doc Identidad", "Nro Doc Identidad"}
	data := [][]string{
		{"20123456789", "1", "E001", "516", "", "6", "20510931514"},      // factura
		{"20123456789", "7", "FF01", "00000003", "", "6", "20604778191"}, // nota de crédito
		{"20123456789", "12", "0001", "5", "", "6", "20604778191"},       // ticket: no descargable
		{"20123456789", "3", "B001", "1", "50", "1", "00000000"},         // boletas por rango
		{"20123456789", "1", "F001", "7", "", "1", "12345678"},           // emisor sin RUC
	}
	f := excelize.NewFile()
	sh := f.GetSheetName(0)
	for i, c := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sh, cell, c)
	}
	for r, row := range data {
		for i, v := range row {
			cell, _ := excelize.CoordinatesToCellName(i+1, r+2)
			_ = f.SetCellValue(sh, cell, v)
		}
	}
	buf, _ := f.WriteToBuffer()
	refs, skipped, err := cpeLinesFromExcel(buf.Bytes(), sireLibroCompras, "202610", "20123456789")
	if err != nil || len(refs) != 2 || skipped != 3 {
		t.Fatalf("compras: %v refs=%+v skipped=%d", err, refs, skipped)
	}
	if refs[0].Ruc != "20510931514" || refs[0].Tipo != "01" || refs[0].Numero != "516" || refs[1].Tipo != "07" || refs[1].Numero != "3" {
		t.Errorf("refs: %+v", refs)
	}
	// En ventas el emisor es la propia empresa.
	refs, _, err = cpeLinesFromExcel(buf.Bytes(), sireLibroVentas, "202610", "20123456789")
	if err != nil || refs[0].Ruc != "20123456789" {
		t.Fatalf("ventas: %v %+v", err, refs)
	}
}

func TestCpe_ElegirTiposYCompletarLoQueFalta(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) {
		return 200, cpeZipJSON(t, "a.bin", "contenido-"+p[strings.LastIndex(p, "/")+1:])
	}}
	svc, cid := cpeSetup(t, sess)
	ref := []CpeRef{{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "9"}}

	if _, err := svc.Start(cid, nil, 1, ref, []string{"xml"}); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	if !rows[0].HasXML || rows[0].HasPDF || rows[0].HasCDR || rows[0].Status != models.SireCpeReady {
		t.Fatalf("solo XML: %+v", rows[0])
	}
	if len(sess.calls) != 1 || !strings.HasSuffix(sess.calls[0], "/02") {
		t.Fatalf("debía pedir solo el XML: %v", sess.calls)
	}

	// Pedir XML y PDF: el XML ya está, solo se pide el PDF.
	res, err := svc.Start(cid, nil, 1, ref, []string{"pdf", "xml"})
	if err != nil || res.Ready != 0 {
		t.Fatalf("segunda tanda: %v %+v", err, res)
	}
	rows = cpeWait(t, cid)
	if !rows[0].HasXML || !rows[0].HasPDF || rows[0].HasCDR {
		t.Fatalf("XML y PDF: %+v", rows[0])
	}
	if len(sess.calls) != 2 || !strings.HasSuffix(sess.calls[1], "/01") {
		t.Fatalf("debía pedir solo el PDF que faltaba: %v", sess.calls)
	}
	if string(rows[0].XML) != "contenido-02" {
		t.Errorf("el XML anterior no debe perderse: %q", rows[0].XML)
	}

	// Ya están los dos: no se consulta de nuevo.
	res, _ = svc.Start(cid, nil, 1, ref, []string{"pdf", "xml"})
	if res.Ready != 1 || len(sess.calls) != 2 {
		t.Fatalf("no debía consultar: %+v %v", res, sess.calls)
	}

	// ZIP solo con los XML.
	z, _, err := svc.Zip(cid, nil, "", "", []string{"xml"})
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if len(zr.File) != 2 || !strings.HasSuffix(zr.File[0].Name, ".xml") || zr.File[1].Name != "resumen.csv" {
		t.Errorf("ZIP de XML: %d archivos", len(zr.File))
	}
	if _, err := svc.Start(cid, nil, 1, ref, []string{"zip"}); err == nil {
		t.Error("un tipo inválido debe rechazarse")
	}
}

// Una tanda admite hasta cpeMaxPerBatch comprobantes: uno más se rechaza con el tope en el mensaje, sin tocar SUNAT.
func TestCpe_TopePorTanda(t *testing.T) {
	sess := &fakeCpeConsulta{}
	svc, companyID := cpeSetup(t, sess)
	if cpeMaxPerBatch != 250 {
		t.Fatalf("el tope por tanda acordado es 250, hay %d", cpeMaxPerBatch)
	}
	refs := make([]CpeRef, 0, cpeMaxPerBatch+1)
	for i := 1; i <= cpeMaxPerBatch+1; i++ {
		refs = append(refs, CpeRef{Ruc: "20610043098", Tipo: "01", Serie: "F001", Numero: strconv.Itoa(i)})
	}
	_, err := svc.Start(companyID, nil, 1, refs, nil)
	var se *SireError
	if !errors.As(err, &se) || !strings.Contains(se.Message, "250 comprobantes por vez") {
		t.Fatalf("251 comprobantes debían rechazarse: %v", err)
	}
}

const cpeGenericError = `{"message":"There was an error processing your request. It has been logged (ID 1fd23946e120b82f)."}`

func cpeZipMulti(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		fw, _ := w.Create(f[0])
		_, _ = fw.Write([]byte(f[1]))
	}
	_ = w.Close()
	return []byte(`{"nomArchivo":"x.zip","valArchivo":"` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"}`)
}

func TestCpe_ClasificaLasRespuestasDeSunat(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   cpeOutcome
	}{
		{500, cpeGenericError, cpeTransient},
		{400, cpeGenericError, cpeTransient}, // el mensaje manda, no el código
		{503, ``, cpeTransient},
		{429, ``, cpeTransient},
		{422, `{"errors":[{"codError":"113","desError":"El comprobante no existe"}]}`, cpeAbsent},
		{404, `{"message":"Resource not found"}`, cpeAbsent},
		{422, `{"msg":"No hay resultados para la consulta realizada."}`, cpeAbsent},
	}
	for _, c := range cases {
		if got, msg := classifyCpeFailure(c.status, []byte(c.body)); got != c.want {
			t.Errorf("HTTP %d %q: %v (%s), quería %v", c.status, c.body, got, msg, c.want)
		}
	}
}

// Un error temporal de SUNAT se reintenta solo y el comprobante se baja completo.
func TestCpe_ErrorTemporalSeReintentaYSeRecupera(t *testing.T) {
	seen := map[string]int{}
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) {
		seen[p]++
		if seen[p] <= 2 { // los dos primeros intentos de cada archivo fallan
			return 500, []byte(cpeGenericError)
		}
		return 200, cpeZipJSON(t, "a.bin", "contenido")
	}}
	svc, cid := cpeSetup(t, sess)
	if _, err := svc.Start(cid, nil, 1, []CpeRef{{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "9"}}, nil); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	if rows[0].Status != models.SireCpeReady || !rows[0].HasPDF || !rows[0].HasXML || !rows[0].HasCDR || rows[0].ErrorMessage != "" {
		t.Fatalf("debía recuperarse: %+v", rows[0])
	}
}

// Un error temporal nunca se guarda como «SUNAT no lo tiene» a la primera: queda como error (pendiente) y solo tras varios
// intentos seguidos sin entregar nada se da por «SUNAT no lo entrega».
func TestCpe_ErrorTemporalNoEsSinCpe(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) { return 500, []byte(cpeGenericError) }}
	svc, cid := cpeSetup(t, sess)
	ref := []CpeRef{{Ruc: "20100047218", Tipo: "01", Serie: "FN01", Numero: "46064975"}}
	for intento := 1; intento <= cpeMaxAttempts; intento++ {
		if _, err := svc.Start(cid, nil, 1, ref, nil); err != nil {
			t.Fatal(err)
		}
		rows := cpeWait(t, cid)
		r := rows[0]
		if intento < cpeMaxAttempts {
			if r.Status != models.SireCpeFailed || !strings.Contains(r.ErrorMessage, "Error temporal") || r.Attempts != intento {
				t.Fatalf("intento %d: debía quedar como error temporal: %+v", intento, r)
			}
			continue
		}
		if r.Status != models.SireCpeMissing || !strings.Contains(r.ErrorMessage, "tras 3 intentos") {
			t.Fatalf("tras %d intentos debía darse por «SUNAT no lo entrega»: %+v", intento, r)
		}
	}
}

// Un archivo que falla no frena a los demás: el XML llega aunque el PDF falle y el CDR no exista.
func TestCpe_UnArchivoNoFrenaAlOtro(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) {
		switch {
		case strings.HasSuffix(p, "/01"):
			return 500, []byte(cpeGenericError)
		case strings.HasSuffix(p, "/02"):
			return 200, cpeZipJSON(t, "a.xml", "<Invoice/>")
		}
		return 422, []byte(`{"msg":"No hay resultados para la consulta realizada."}`)
	}}
	svc, cid := cpeSetup(t, sess)
	if _, err := svc.Start(cid, nil, 1, []CpeRef{{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "9"}}, nil); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	r := rows[0]
	if r.Status != models.SireCpeReady || !r.HasXML || r.HasPDF || r.HasCDR || string(r.XML) != "<Invoice/>" {
		t.Fatalf("el XML debía guardarse: %+v", r)
	}
	if !strings.Contains(r.ErrorMessage, "Faltan archivos") {
		t.Errorf("debía avisar lo que falta: %q", r.ErrorMessage)
	}
	// «No hay resultados» es definitivo: el CDR se pidió una sola vez (el PDF, en cambio, se reintentó).
	cdr := 0
	for _, c := range sess.calls {
		if strings.HasSuffix(c, "/03") {
			cdr++
		}
	}
	if cdr != 1 {
		t.Errorf("el CDR que SUNAT dice no tener se pidió %d veces", cdr)
	}
}

// Si SUNAT mete el CDR dentro del ZIP del XML, se guarda de ahí y no se pide aparte.
func TestCpe_CdrDentroDelZipDelXml(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) {
		switch {
		case strings.HasSuffix(p, "/01"):
			return 200, cpeZipJSON(t, "a.pdf", "%PDF")
		case strings.HasSuffix(p, "/02"):
			return 200, cpeZipMulti(t, [2]string{"20604778191-01-E001-9.xml", "<Invoice/>"}, [2]string{"R-20604778191-01-E001-9.xml", "<ApplicationResponse/>"})
		}
		return 500, []byte(cpeGenericError)
	}}
	svc, cid := cpeSetup(t, sess)
	if _, err := svc.Start(cid, nil, 1, []CpeRef{{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "9"}}, nil); err != nil {
		t.Fatal(err)
	}
	r := cpeWait(t, cid)[0]
	if r.Status != models.SireCpeReady || string(r.XML) != "<Invoice/>" || string(r.CDR) != "<ApplicationResponse/>" || !r.HasCDR {
		t.Fatalf("XML y CDR del mismo ZIP: %+v xml=%q cdr=%q", r, r.XML, r.CDR)
	}
	for _, c := range sess.calls {
		if strings.HasSuffix(c, "/03") {
			t.Errorf("no debía pedir el CDR aparte: %v", sess.calls)
		}
	}
}

// Si SUNAT falla muchas veces seguidas se pausa y, si sigue igual, lo pendiente queda como error temporal (no se cuelga).
func TestCpe_SunatCaidoNoSeCuelga(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) { return 503, nil }}
	svc, cid := cpeSetup(t, sess)
	opens := 0
	svc.openFn = func(uint, []uint, uint) (cpeSession, error) { opens++; return sess, nil }
	refs := []CpeRef{}
	for i := 1; i <= 12; i++ {
		refs = append(refs, CpeRef{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: strconv.Itoa(i)})
	}
	if _, err := svc.Start(cid, nil, 1, refs, nil); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	for _, r := range rows {
		if r.Status == models.SireCpeMissing || r.Status == models.SireCpeProcessing {
			t.Fatalf("con SUNAT caído no debe darse por «sin CPE»: %+v", r)
		}
	}
	if opens < 2 {
		t.Errorf("tras las pausas debía abrir sesiones nuevas: %d", opens)
	}
}

// Al arrancar el servidor se retoma lo que quedó «en proceso» y se da por interrumpido lo que lleva demasiado.
func TestCpe_ReanudaLoPendienteAlArrancar(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) { return 200, cpeZipJSON(t, "a.bin", "contenido") }}
	svc, cid := cpeSetup(t, sess)
	mk := func(num string, created time.Time) {
		row := models.SireCpeFile{CompanyID: cid, Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: num, Lado: "receptor", Status: models.SireCpeProcessing, Want: "pdf", CreatedAt: created}
		if err := database.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	mk("1", time.Now().Add(-10*time.Minute))
	mk("2", time.Now().Add(-5*time.Hour))
	svc.ResumePending()
	rows := cpeWait(t, cid)
	if rows[0].Status != models.SireCpeReady || !rows[0].HasPDF {
		t.Errorf("lo reciente debía retomarse: %+v", rows[0])
	}
	if rows[1].Status != models.SireCpeFailed || !strings.Contains(rows[1].ErrorMessage, "interrumpió") {
		t.Errorf("lo viejo debía darse por interrumpido: %+v", rows[1])
	}
}

// Una cola que sigue corriendo no se da por interrumpida aunque lleve más de 45 minutos.
func TestCpe_ColaActivaNoSeExpira(t *testing.T) {
	svc, cid := cpeSetup(t, &fakeCpeConsulta{})
	row := models.SireCpeFile{CompanyID: cid, Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "1", Lado: "receptor", Status: models.SireCpeProcessing, CreatedAt: time.Now().Add(-2 * time.Hour)}
	if err := database.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	cpeActive.Store(cid, true)
	svc.expireStale(cid)
	var cur models.SireCpeFile
	database.DB.First(&cur, row.ID)
	if cur.Status != models.SireCpeProcessing {
		t.Fatalf("con la cola activa no debía expirar: %s", cur.Status)
	}
	cpeActive.Delete(cid)
	svc.expireStale(cid)
	database.DB.First(&cur, row.ID)
	if cur.Status != models.SireCpeFailed {
		t.Fatalf("sin cola activa sí debía expirar: %s", cur.Status)
	}
}

// El ZIP trae un resumen.csv con el estado de todos, también de los que no se pudieron bajar.
func TestCpe_ZipTraeResumen(t *testing.T) {
	svc, cid := cpeSetup(t, &fakeCpeConsulta{})
	ok := models.SireCpeFile{CompanyID: cid, Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "1", Lado: "receptor", Status: models.SireCpeReady, HasPDF: true, PDF: []byte("%PDF")}
	bad := models.SireCpeFile{CompanyID: cid, Ruc: "20100047218", Tipo: "01", Serie: "FN01", Numero: "7", Lado: "receptor", Status: models.SireCpeMissing, ErrorMessage: "SUNAT no lo entregó tras 3 intentos"}
	database.DB.Create(&ok)
	database.DB.Create(&bad)
	z, n, err := svc.Zip(cid, []uint{ok.ID, bad.ID}, "", "", nil)
	if err != nil || n != 1 {
		t.Fatalf("Zip: %v %d", err, n)
	}
	zr, _ := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	var csvText string
	for _, f := range zr.File {
		if f.Name == "resumen.csv" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			csvText = string(b)
		}
	}
	for _, want := range []string{"E001,1,Parcial", "FN01,7,SUNAT no lo entrega", "tras 3 intentos"} {
		if !strings.Contains(csvText, want) {
			t.Errorf("el resumen no trae %q:\n%s", want, csvText)
		}
	}
}

// Un emisor que siempre falla (un banco) no se confunde con una caída de SUNAT: se deja de insistir con él, no se corta la tanda y
// los comprobantes de otros emisores se bajan.
func TestCpe_EmisorQueSiempreFallaNoCortaLaTanda(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) {
		if strings.HasPrefix(p, "20100047218-") { // el banco
			return 500, []byte(cpeGenericError)
		}
		return 200, cpeZipJSON(t, "a.bin", "contenido")
	}}
	svc, cid := cpeSetup(t, sess)
	var refs []CpeRef
	for i := 1; i <= 20; i++ {
		refs = append(refs, CpeRef{Ruc: "20100047218", Tipo: "01", Serie: "FN01", Numero: strconv.Itoa(i)})
		if i%5 == 0 { // entre los del banco, comprobantes de otro emisor
			refs = append(refs, CpeRef{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: strconv.Itoa(i)})
		}
	}
	if _, err := svc.Start(cid, nil, 1, refs, nil); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	banco, otros := 0, 0
	for _, r := range rows {
		if r.Ruc == "20100047218" {
			if r.Status != models.SireCpeFailed || strings.Contains(r.ErrorMessage, "no está respondiendo") {
				t.Fatalf("el banco debía quedar como error temporal, no como caída de SUNAT: %+v", r)
			}
			banco++
			continue
		}
		if r.Status != models.SireCpeReady || !r.HasPDF || !r.HasXML || !r.HasCDR {
			t.Fatalf("los de otro emisor debían bajarse completos: %+v", r)
		}
		otros++
	}
	if banco != 20 || otros != 4 {
		t.Fatalf("banco %d, otros %d", banco, otros)
	}
	// Con los primeros 3 del banco se insiste (3 intentos × 3 archivos × 3 vueltas); con el resto, una vez por archivo y vuelta.
	// Insistir con los 20 costaría 20×3×3×3 = 540 consultas.
	if n := len(sess.calls); n > 300 {
		t.Errorf("se siguió insistiendo con el emisor que siempre falla: %d consultas", n)
	}
}

// Con SUNAT caído para todos los emisores, la tanda hace sus pausas y termina dejando todo como error temporal.
func TestCpe_SunatCaidoParaTodosTerminaComoErrorTemporal(t *testing.T) {
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) { return 503, nil }}
	svc, cid := cpeSetup(t, sess)
	var refs []CpeRef
	for i := 1; i <= 14; i++ {
		refs = append(refs, CpeRef{Ruc: "2060477" + strconv.Itoa(1000+i), Tipo: "01", Serie: "E001", Numero: "1"})
	}
	if _, err := svc.Start(cid, nil, 1, refs, nil); err != nil {
		t.Fatal(err)
	}
	for _, r := range cpeWait(t, cid) {
		if r.Status != models.SireCpeFailed {
			t.Fatalf("con SUNAT caído debía quedar como error temporal: %+v", r)
		}
	}
}

// Cancelar detiene la descarga: lo que ya llegó se conserva y los comprobantes sin nada vuelven a «pendiente» (se quitan).
func TestCpe_CancelarConservaLoBajadoYLiberaLoDemas(t *testing.T) {
	var svc *SireCpeService
	var cid uint
	first := true
	sess := &fakeCpeConsulta{respond: func(p string) (int, []byte) {
		if first {
			first = false
			svc.Cancel(cid) // el usuario pulsa «Cancelar» mientras baja el primer archivo
		}
		return 200, cpeZipJSON(t, "a.bin", "contenido")
	}}
	svc, cid = cpeSetup(t, sess)
	var refs []CpeRef
	for i := 1; i <= 5; i++ {
		refs = append(refs, CpeRef{Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: strconv.Itoa(i)})
	}
	if _, err := svc.Start(cid, nil, 1, refs, nil); err != nil {
		t.Fatal(err)
	}
	rows := cpeWait(t, cid)
	if len(rows) != 1 {
		t.Fatalf("los que no bajaron nada debían quitarse; quedaron %d", len(rows))
	}
	r := rows[0]
	if r.Status != models.SireCpeReady || !r.HasPDF || !strings.Contains(r.ErrorMessage, "canceló") {
		t.Fatalf("el primero debía conservar lo bajado: %+v", r)
	}
	if n := len(sess.calls); n > 3 {
		t.Errorf("tras cancelar no debía seguir consultando a SUNAT: %d consultas", n)
	}
	// Otra descarga después de cancelar funciona normal.
	first = false
	if _, err := svc.Start(cid, nil, 1, refs[1:2], nil); err != nil {
		t.Fatal(err)
	}
	rows = cpeWait(t, cid)
	if len(rows) != 2 || rows[1].Status != models.SireCpeReady || !rows[1].HasXML {
		t.Fatalf("después de cancelar debía poder volver a descargar: %+v", rows)
	}
}

// Una descarga huérfana (sin tanda corriendo, p. ej. tras un reinicio) también se puede cancelar.
func TestCpe_CancelarUnaColaHuerfana(t *testing.T) {
	svc, cid := cpeSetup(t, &fakeCpeConsulta{})
	row := models.SireCpeFile{CompanyID: cid, Ruc: "20604778191", Tipo: "01", Serie: "E001", Numero: "1", Lado: "receptor", Status: models.SireCpeProcessing}
	if err := database.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if n := svc.Cancel(cid); n != 1 {
		t.Fatalf("debía cancelar 1: %d", n)
	}
	var left int64
	database.DB.Model(&models.SireCpeFile{}).Where("company_id = ?", cid).Count(&left)
	if left != 0 {
		t.Fatalf("debía quedar vacío: %d", left)
	}
	if n := svc.Cancel(cid); n != 0 {
		t.Errorf("sin nada en proceso no hay qué cancelar: %d", n)
	}
}
