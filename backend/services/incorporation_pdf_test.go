package services

import "testing"

// Sin LibreOffice en el equipo la opción PDF no se ofrece y pedirla da un aviso claro (en el servidor con LibreOffice convierte).
func TestIncorporationPDF_SinConvertidorAvisa(t *testing.T) {
	s, _ := setupIncorporationTest(t)
	if IncorporationPDFAvailable() {
		t.Skip("este equipo tiene LibreOffice: la conversión real se prueba a mano")
	}
	if _, _, err := s.GeneratedPDF(1, 1); err == nil || err.Error() == "" {
		t.Errorf("debía avisar que no hay convertidor: %v", err)
	}
}
