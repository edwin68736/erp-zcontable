package controllers

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func downloadsApp() *fiber.App {
	app := fiber.New()
	app.Get("/api/downloads/:name", DownloadFile)
	return app
}

func TestDescargaExtensionEsUnZipConLoNecesario(t *testing.T) {
	res, err := downloadsApp().Test(httptest.NewRequest(http.MethodGet, "/api/downloads/ZContableAccesos.zip", nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("content-type %q", ct)
	}
	if cd := res.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, "ZContableAccesos.zip") {
		t.Fatalf("content-disposition %q", cd)
	}
	body, _ := io.ReadAll(res.Body)
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("no es un zip válido: %v", err)
	}
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, want := range []string{"manifest.json", "background.js", "erp-bridge.js", "fill.js", "filler.js"} {
		if !have[want] {
			t.Errorf("el zip de la extensión no trae %s", want)
		}
	}
	if have["e2e.mjs"] || have["test/e2e.mjs"] {
		t.Error("el zip no debe llevar las pruebas")
	}
}

func TestDescargaAuxiliarEsUnEjecutableDeWindows(t *testing.T) {
	res, err := downloadsApp().Test(httptest.NewRequest(http.MethodGet, "/api/downloads/ZContableHelper.exe", nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	body, _ := io.ReadAll(res.Body)
	if len(body) < 1<<20 || body[0] != 'M' || body[1] != 'Z' {
		t.Fatalf("no parece un .exe de Windows (%d bytes, empieza por %q)", len(body), body[:2])
	}
	if cd := res.Header.Get("Content-Disposition"); !strings.Contains(cd, "ZContableHelper.exe") {
		t.Fatalf("content-disposition %q", cd)
	}
	if res.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("cache-control %q", res.Header.Get("Cache-Control"))
	}
}

func TestSoloSeSirveLaListaCerrada(t *testing.T) {
	for _, name := range []string{"main.go", "..%2F..%2F.env", "zcontableaccesos.zip", "ZContableAccesos.zip.bak", "go.mod"} {
		res, err := downloadsApp().Test(httptest.NewRequest(http.MethodGet, "/api/downloads/"+name, nil))
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 404 {
			t.Errorf("%q debía dar 404, dio %d", name, res.StatusCode)
		}
	}
}
