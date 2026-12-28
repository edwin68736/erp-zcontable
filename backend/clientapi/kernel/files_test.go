package kernel

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateStore_rutasSeguras(t *testing.T) {
	root := t.TempDir()
	s := NewPrivateStore(root)
	if err := s.Save("a/b/c.pdf", []byte("hola")); err != nil {
		t.Fatal(err)
	}
	if b, err := s.Read("a/b/c.pdf"); err != nil || string(b) != "hola" {
		t.Fatalf("leer: %v %q", err, b)
	}
	// Sin archivos temporales sueltos tras guardar.
	entries, _ := os.ReadDir(filepath.Join(root, "a", "b"))
	if len(entries) != 1 {
		t.Errorf("quedaron archivos temporales: %v", entries)
	}
	for _, bad := range []string{"", "../x", "a/../../x", "/etc/passwd", "C:/x", `a\b`, "a//b", "./a", "a/."} {
		if err := s.Save(bad, []byte("x")); err == nil {
			t.Errorf("Save(%q) debía rechazarse", bad)
		}
		if _, err := s.Read(bad); err == nil {
			t.Errorf("Read(%q) debía rechazarse", bad)
		}
	}
	if err := s.Remove("a/b/c.pdf"); err != nil {
		t.Error(err)
	}
	if err := s.Remove("a/b/c.pdf"); err != nil {
		t.Errorf("borrar lo que no existe no es error: %v", err)
	}
	if _, err := s.Read("a/b/c.pdf"); !os.IsNotExist(err) {
		t.Errorf("tras borrar: %v", err)
	}
	// Deshabilitado.
	if d := NewPrivateStore(""); d.Enabled() || d.Save("x", nil) != ErrStoreDisabled {
		t.Errorf("sin carpeta debe estar deshabilitado")
	}
}

func TestReadPublicImage_soloBajoStorage(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "firm"), 0o755)
	os.WriteFile(filepath.Join(root, "firm", "logo.png"), []byte("png"), 0o644)
	os.WriteFile(filepath.Join(filepath.Dir(root), "secreto.txt"), []byte("secreto"), 0o644)
	if b := ReadPublicImage(root, "/storage/firm/logo.png"); string(b) != "png" {
		t.Errorf("logo: %q", b)
	}
	if b := ReadPublicImage(root, "/storage/firm/logo.png?v=2"); string(b) != "png" {
		t.Errorf("con query: %q", b)
	}
	for _, bad := range []string{"", "https://evil.example/x.png", "/storage/../secreto.txt", "/storage/firm/../../secreto.txt", "/otra/firm/logo.png", "storage/firm/logo.png"} {
		if b := ReadPublicImage(root, bad); b != nil {
			t.Errorf("ReadPublicImage(%q) debía ser nil: %q", bad, b)
		}
	}
	if b := ReadPublicImage("", "/storage/firm/logo.png"); b != nil {
		t.Errorf("sin carpeta pública: %q", b)
	}
}

func TestNormalizeImage_rechazaBasura(t *testing.T) {
	if _, _, _, ok := NormalizeImage([]byte("no soy una imagen")); ok {
		t.Error("texto no es imagen")
	}
	if _, _, _, ok := NormalizeImage(nil); ok {
		t.Error("vacío no es imagen")
	}
}

func TestPDFMoney(t *testing.T) {
	for in, want := range map[float64]string{0: "S/ 0.00", 590: "S/ 590.00", 1234567.891: "S/ 1,234,567.89", -1500.5: "-S/ 1,500.50", 999.999: "S/ 1,000.00"} {
		if got := PDFMoney(in); got != want {
			t.Errorf("PDFMoney(%v) = %q, quiero %q", in, got, want)
		}
	}
}
