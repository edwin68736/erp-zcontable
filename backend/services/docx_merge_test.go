package services

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

// docxWith arma un .docx con el cuerpo dado (XML crudo) para probar casos que Word produce de verdad: variables partidas en tramos.
func docxWith(t *testing.T, body string) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for name, data := range map[string]string{
		"[Content_Types].xml": `<Types/>`,
		"word/document.xml":   `<w:document xmlns:w="x"><w:body>` + body + `</w:body></w:document>`,
		"word/header1.xml":    `<w:hdr xmlns:w="x"><w:p><w:r><w:t>{{razon_social}}</w:t></w:r></w:p></w:hdr>`,
		"word/media/a.bin":    "binario",
	} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(data))
	}
	_ = zw.Close()
	return out.Bytes()
}

func docxPart(t *testing.T, data []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			return string(b)
		}
	}
	t.Fatalf("no está %s", name)
	return ""
}

func TestDocxMerge_VariablePartidaEnTramosConservaFormato(t *testing.T) {
	// «{{razon_» «social}}» partido en dos tramos con formato distinto, más una variable con espacios.
	body := `<w:p><w:pPr/><w:r><w:rPr><w:b/></w:rPr><w:t>Empresa: {{razon_</w:t></w:r><w:proofErr w:type="x"/><w:r><w:rPr><w:i/></w:rPr><w:t>social}} y {{ ciudad }}.</w:t></w:r></w:p>`
	out, rep, err := DocxMerge(docxWith(t, body), map[string]string{"razon_social": "AGRO & SUR", "ciudad": "AREQUIPA"}, nil, incDocVarKnown)
	if err != nil {
		t.Fatal(err)
	}
	x := docxPart(t, out, "word/document.xml")
	if !strings.Contains(x, "Empresa: AGRO &amp; SUR") || !strings.Contains(x, " y AREQUIPA.") {
		t.Fatalf("no reemplazó: %s", x)
	}
	if !strings.Contains(x, "<w:b/>") || !strings.Contains(x, "<w:i/>") || strings.Contains(x, "{{") {
		t.Fatalf("perdió el formato o dejó llaves: %s", x)
	}
	if h := docxPart(t, out, "word/header1.xml"); !strings.Contains(h, "AGRO &amp; SUR") {
		t.Errorf("el encabezado también se llena: %s", h)
	}
	if docxPart(t, out, "word/media/a.bin") != "binario" {
		t.Error("los demás archivos se copian tal cual")
	}
	if len(rep.Unknown) != 0 || len(rep.Empty) != 0 {
		t.Errorf("sin avisos: %+v", rep)
	}
}

func TestDocxMerge_RepiteFilasYParrafosPorSocioYAvisa(t *testing.T) {
	body := `<w:p><w:r><w:t>Socios de {{razon_social}}</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>{{socio.nombre}}</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>{{socio.porcentaje}} %</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:r><w:t>Firma: {{socio.nombre}}</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>{{ruc}} {{variable_rara}}</w:t></w:r></w:p>`
	partners := []map[string]string{
		{"socio.nombre": "Ana", "socio.porcentaje": "60.00"},
		{"socio.nombre": "Luis", "socio.porcentaje": "40.00"},
	}
	out, rep, err := DocxMerge(docxWith(t, body), map[string]string{"razon_social": "X", "ruc": ""}, partners, incDocVarKnown)
	if err != nil {
		t.Fatal(err)
	}
	x := docxPart(t, out, "word/document.xml")
	if strings.Count(x, "<w:tr>") != 2 || strings.Count(x, "Firma: ") != 2 {
		t.Fatalf("debía repetir fila y párrafo por socio: %s", x)
	}
	for _, want := range []string{"Ana", "Luis", "60.00 %", "40.00 %", "Firma: Ana", "Firma: Luis"} {
		if !strings.Contains(x, want) {
			t.Errorf("falta %q", want)
		}
	}
	if len(rep.Unknown) != 1 || rep.Unknown[0] != "variable_rara" || len(rep.Empty) != 1 || rep.Empty[0] != "ruc" {
		t.Errorf("avisos: %+v", rep)
	}

	// Sin socios la repetición no produce filas y se avisa.
	out, rep, _ = DocxMerge(docxWith(t, body), map[string]string{"razon_social": "X"}, nil, incDocVarKnown)
	if !rep.NoRows || strings.Contains(docxPart(t, out, "word/document.xml"), "<w:tr>") {
		t.Errorf("sin socios: %+v", rep)
	}
}

func TestDocxMerge_SaltosDeLineaYArchivoInvalido(t *testing.T) {
	out, _, _ := DocxMerge(docxWith(t, `<w:p><w:r><w:t>{{socios_detalle}}</w:t></w:r></w:p>`), map[string]string{"socios_detalle": "Ana\nLuis"}, nil, incDocVarKnown)
	if !strings.Contains(docxPart(t, out, "word/document.xml"), `Ana</w:t><w:br/><w:t xml:space="preserve">Luis`) {
		t.Error("los saltos de línea deben ser <w:br/>")
	}
	if _, err := DocxVariables([]byte("esto no es un zip")); err == nil {
		t.Error("un archivo que no es .docx debe rechazarse")
	}
	vars, err := DocxVariables(BuildSampleDocx([]string{"{{razon_social}} {{socio.nombre}}", "{{razon_social}}"}))
	if err != nil || len(vars) != 2 || vars[0] != "razon_social" || vars[1] != "socio.nombre" {
		t.Errorf("variables: %v %v", vars, err)
	}
}
