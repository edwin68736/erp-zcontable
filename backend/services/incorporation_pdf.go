package services

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Salida en PDF de los documentos generados. Se convierte el Word con LibreOffice en modo sin pantalla, y solo si está instalado en
// el servidor: si no, la opción no se ofrece y el estudio descarga el Word como siempre. El PDF se guarda junto al Word para no
// reconvertir en cada descarga (el Word generado no cambia: cada generación crea un documento nuevo).

var (
	pdfOnce sync.Once
	pdfBin  string
	pdfMu   sync.Mutex // LibreOffice no tolera dos conversiones a la vez con el mismo perfil
)

// incPDFBinary ruta de LibreOffice (soffice) o vacío si no está instalado.
func incPDFBinary() string {
	pdfOnce.Do(func() {
		names := []string{"soffice", "libreoffice"}
		for _, n := range names {
			if p, err := exec.LookPath(n); err == nil {
				pdfBin = p
				return
			}
		}
		if runtime.GOOS == "windows" {
			for _, p := range []string{`C:\Program Files\LibreOffice\program\soffice.exe`, `C:\Program Files (x86)\LibreOffice\program\soffice.exe`} {
				if _, err := os.Stat(p); err == nil {
					pdfBin = p
					return
				}
			}
		}
	})
	return pdfBin
}

// IncorporationPDFAvailable indica si este servidor puede convertir a PDF.
func IncorporationPDFAvailable() bool { return incPDFBinary() != "" }

// GeneratedPDF devuelve la ruta del PDF de un documento generado (lo convierte la primera vez) y el nombre sugerido.
func (s *IncorporationService) GeneratedPDF(fileID, id uint) (string, string, error) {
	bin := incPDFBinary()
	if bin == "" {
		return "", "", errors.New("Este servidor no puede convertir a PDF: descargue el Word")
	}
	src, name, err := s.GeneratedFile(fileID, id)
	if err != nil {
		return "", "", err
	}
	pdfName := strings.TrimSuffix(name, filepath.Ext(name)) + ".pdf"
	cached := src + ".pdf"
	if st, err := os.Stat(cached); err == nil && st.Size() > 0 {
		return cached, pdfName, nil
	}
	pdfMu.Lock()
	defer pdfMu.Unlock()
	if st, err := os.Stat(cached); err == nil && st.Size() > 0 {
		return cached, pdfName, nil
	}
	work, err := os.MkdirTemp("", "inc-pdf-*")
	if err != nil {
		return "", "", errors.New("No se pudo preparar la conversión a PDF")
	}
	defer os.RemoveAll(work)
	// LibreOffice convierte por la extensión: copia con .docx en una carpeta de trabajo propia.
	in := filepath.Join(work, "doc.docx")
	data, err := os.ReadFile(src)
	if err != nil {
		return "", "", errors.New("No se encontró el documento generado")
	}
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return "", "", errors.New("No se pudo preparar la conversión a PDF")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	profile := "file:///" + strings.TrimPrefix(filepath.ToSlash(filepath.Join(work, "profile")), "/")
	cmd := exec.CommandContext(ctx, bin, "--headless", "--norestore", "-env:UserInstallation="+profile, "--convert-to", "pdf", "--outdir", work, in)
	if err := cmd.Run(); err != nil {
		return "", "", errors.New("No se pudo convertir el documento a PDF")
	}
	out, err := os.ReadFile(filepath.Join(work, "doc.pdf"))
	if err != nil || len(out) == 0 {
		return "", "", errors.New("No se pudo convertir el documento a PDF")
	}
	if err := os.WriteFile(cached, out, 0o600); err != nil {
		return "", "", errors.New("No se pudo guardar el PDF")
	}
	return cached, pdfName, nil
}
