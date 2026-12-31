package services

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Motor de plantillas Word (.docx) con variables {{nombre}} para Constitución de empresas (D22).
//
//   - Word suele partir «{{razon_social}}» en varios tramos (<w:r>) al editar; aquí se junta el texto de cada párrafo, se
//     reemplaza y se devuelve a los tramos, así que la plantilla puede editarse libremente en Word.
//   - Un párrafo o una fila de tabla que usa variables {{socio.…}} se repite una vez por socio.
//   - El formato (negritas, fuentes, tablas, encabezados) no se toca: solo cambia el texto de las variables.

var (
	docxParaRe = regexp.MustCompile(`(?s)<w:p(?:\s[^>]*[^/>])?>.*?</w:p>`)
	docxRowRe  = regexp.MustCompile(`(?s)<w:tr(?:\s[^>]*[^/>])?>.*?</w:tr>`)
	docxTextRe = regexp.MustCompile(`(?s)<w:t(?:\s[^>]*[^/>])?>([^<]*)</w:t>`)
	docxVarRe  = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.]+)\s*\}\}`)
	docxPartRe = regexp.MustCompile(`^word/(document|header\d*|footer\d*)\.xml$`)
)

const docxMaxPart = 30 << 20 // tope al descomprimir una parte del documento

var (
	docxUnescape = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'")
	docxEscape   = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
)

// DocxReport lo que el motor encontró al llenar una plantilla.
type DocxReport struct {
	Used    []string // todas las variables que usa la plantilla
	Unknown []string // variables que el sistema no conoce (probable error de escritura)
	Empty   []string // variables conocidas pero sin dato en este expediente
	NoRows  bool     // la plantilla repite por socio pero el expediente no tiene socios
}

type docxCollector struct {
	used, unknown, empty map[string]bool
	noRows               bool
}

func (c *docxCollector) report() *DocxReport {
	keys := func(m map[string]bool) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	return &DocxReport{Used: keys(c.used), Unknown: keys(c.unknown), Empty: keys(c.empty), NoRows: c.noRows}
}

func newDocxCollector() *docxCollector {
	return &docxCollector{used: map[string]bool{}, unknown: map[string]bool{}, empty: map[string]bool{}}
}

type docxRun struct{ start, end int } // posición de un <w:t>…</w:t> dentro del XML del párrafo

func docxRuns(p string) ([]docxRun, []string) {
	idx := docxTextRe.FindAllStringSubmatchIndex(p, -1)
	runs := make([]docxRun, 0, len(idx))
	texts := make([]string, 0, len(idx))
	for _, m := range idx {
		runs = append(runs, docxRun{m[0], m[1]})
		texts = append(texts, docxUnescape.Replace(p[m[2]:m[3]]))
	}
	return runs, texts
}

func docxParaText(p string) string {
	_, texts := docxRuns(p)
	return strings.Join(texts, "")
}

// docxUsesPartner dice si el fragmento (párrafo, fila…) usa variables del socio.
func docxUsesPartner(chunk string) bool {
	for _, p := range docxParaRe.FindAllString(chunk, -1) {
		for _, m := range docxVarRe.FindAllStringSubmatch(docxParaText(p), -1) {
			if strings.HasPrefix(m[1], "socio.") {
				return true
			}
		}
	}
	return false
}

// docxFillPara reemplaza las variables de un párrafo conservando el formato de los tramos.
func docxFillPara(p string, vals map[string]string, col *docxCollector, known func(string) bool) string {
	runs, texts := docxRuns(p)
	if len(runs) == 0 {
		return p
	}
	full := strings.Join(texts, "")
	locs := docxVarRe.FindAllStringSubmatchIndex(full, -1)
	if len(locs) == 0 {
		return p
	}
	// dueño de cada carácter (en bytes de full) → índice de tramo
	owner := make([]int, len(full))
	pos := 0
	for i, t := range texts {
		for j := 0; j < len(t); j++ {
			owner[pos+j] = i
		}
		pos += len(t)
	}
	out := make([]strings.Builder, len(runs))
	cur := 0
	copyRange := func(from, to int) {
		for i := from; i < to; i++ {
			out[owner[i]].WriteByte(full[i])
		}
	}
	for _, m := range locs {
		s, e := m[0], m[1]
		name := full[m[2]:m[3]]
		col.used[name] = true
		copyRange(cur, s)
		val, ok := vals[name]
		switch {
		case !ok && !known(name):
			col.unknown[name] = true
		case strings.TrimSpace(val) == "" && !strings.HasPrefix(name, "socio."):
			col.empty[name] = true // conocida pero sin dato (no está en el mapa o viene vacía)
		}
		out[owner[s]].WriteString(val)
		cur = e
	}
	copyRange(cur, len(full))

	var b strings.Builder
	last := 0
	for i, r := range runs {
		b.WriteString(p[last:r.start])
		txt := docxEscape.Replace(out[i].String())
		txt = strings.ReplaceAll(txt, "\r\n", "\n")
		txt = strings.ReplaceAll(txt, "\n", `</w:t><w:br/><w:t xml:space="preserve">`)
		b.WriteString(`<w:t xml:space="preserve">` + txt + `</w:t>`)
		last = r.end
	}
	b.WriteString(p[last:])
	return b.String()
}

func docxFillChunk(chunk string, vals map[string]string, col *docxCollector, known func(string) bool) string {
	return docxParaRe.ReplaceAllStringFunc(chunk, func(p string) string { return docxFillPara(p, vals, col, known) })
}

func docxMergeXML(xml string, vals map[string]string, partners []map[string]string, col *docxCollector, known func(string) bool) string {
	// repetición por socio: primero filas de tabla, luego párrafos sueltos
	repeat := func(chunk string) string {
		if len(partners) == 0 {
			col.noRows = true
			// se anotan las variables para que el informe las muestre aunque no haya filas
			docxFillChunk(chunk, map[string]string{}, col, known)
			return ""
		}
		var b strings.Builder
		for _, pt := range partners {
			merged := make(map[string]string, len(vals)+len(pt))
			for k, v := range vals {
				merged[k] = v
			}
			for k, v := range pt {
				merged[k] = v
			}
			b.WriteString(docxFillChunk(chunk, merged, col, known))
		}
		return b.String()
	}
	xml = docxRowRe.ReplaceAllStringFunc(xml, func(row string) string {
		if docxUsesPartner(row) {
			return repeat(row)
		}
		return row
	})
	// los párrafos que ya fueron llenados dentro de filas no tienen variables; los demás se tratan uno a uno
	return docxParaRe.ReplaceAllStringFunc(xml, func(p string) string {
		if docxUsesPartner(p) {
			return repeat(p)
		}
		return docxFillPara(p, vals, col, known)
	})
}

func docxReadParts(tpl []byte, fn func(f *zip.File, data []byte) ([]byte, error), keepOthers bool) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(tpl), int64(len(tpl)))
	if err != nil {
		return nil, errors.New("El archivo no es un documento de Word (.docx) válido")
	}
	hasMain := false
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		isPart := docxPartRe.MatchString(f.Name)
		if f.Name == "word/document.xml" {
			hasMain = true
		}
		if !isPart {
			if !keepOthers || f.FileInfo().IsDir() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: f.Modified})
			if err != nil {
				rc.Close()
				return nil, err
			}
			_, err = io.Copy(w, rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, docxMaxPart+1))
		rc.Close()
		if err != nil || len(data) > docxMaxPart {
			return nil, errors.New("El documento de Word es demasiado grande o está dañado")
		}
		nd, err := fn(f, data)
		if err != nil {
			return nil, err
		}
		if keepOthers {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: f.Modified})
			if err != nil {
				return nil, err
			}
			if _, err := w.Write(nd); err != nil {
				return nil, err
			}
		}
	}
	if !hasMain {
		return nil, errors.New("El archivo no es un documento de Word (.docx) válido")
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// DocxVariables lista las variables {{…}} que usa una plantilla (ordenadas, sin repetir). Falla si no es un .docx.
func DocxVariables(tpl []byte) ([]string, error) {
	set := map[string]bool{}
	_, err := docxReadParts(tpl, func(f *zip.File, data []byte) ([]byte, error) {
		for _, p := range docxParaRe.FindAllString(string(data), -1) {
			for _, m := range docxVarRe.FindAllStringSubmatch(docxParaText(p), -1) {
				set[m[1]] = true
			}
		}
		return data, nil
	}, false)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

// DocxMerge llena la plantilla. vals son las variables simples; partners, una fila de variables «socio.*» por socio;
// known dice si un nombre es una variable conocida (para avisar de errores de escritura).
func DocxMerge(tpl []byte, vals map[string]string, partners []map[string]string, known func(string) bool) ([]byte, *DocxReport, error) {
	col := newDocxCollector()
	out, err := docxReadParts(tpl, func(f *zip.File, data []byte) ([]byte, error) {
		return []byte(docxMergeXML(string(data), vals, partners, col, known)), nil
	}, true)
	if err != nil {
		return nil, nil, err
	}
	return out, col.report(), nil
}

// BuildSampleDocx arma un .docx mínimo (para descargar una plantilla de ejemplo y para las pruebas). Cada línea es un párrafo.
func BuildSampleDocx(lines []string) []byte {
	var body strings.Builder
	for _, l := range lines {
		body.WriteString(`<w:p><w:r><w:t xml:space="preserve">` + docxEscape.Replace(l) + `</w:t></w:r></w:p>`)
	}
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() + `</w:body></w:document>`
	files := []struct{ name, data string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", doc},
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range files {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		_, _ = w.Write([]byte(f.data))
	}
	_ = zw.Close()
	return out.Bytes()
}
