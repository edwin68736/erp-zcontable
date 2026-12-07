package main

import "testing"

func TestEscalaDeLaVentanaDePlame(t *testing.T) {
	// Ventana de 800×600 con cada escala de pantalla de Windows.
	for _, c := range []struct {
		escala string
		wd, ht int
		k      float64
	}{
		{"100 %", 800, 600, 0.8},
		{"125 %", 1000, 750, 1},
		{"150 %", 1200, 900, 1.2},
		{"175 %", 1400, 1050, 1.4},
		{"200 %", 1600, 1200, 1.6},
		{"250 %", 2000, 1500, 2},
		{"300 %", 2400, 1800, 2.4},
		{"con bordes de más", 1008, 752, 1.008},
	} {
		k, ok := plameScale(c.wd, c.ht)
		if !ok || k != c.k {
			t.Errorf("%s (%d×%d): escala %v ok=%v, se esperaba %v", c.escala, c.wd, c.ht, k, ok, c.k)
		}
	}
	// Lo que no tiene la forma de PLAME no se toca.
	for _, s := range [][2]int{{0, 0}, {160, 28}, {640, 480}, {1920, 1080}, {1000, 600}, {800, 750}} {
		if _, ok := plameScale(s[0], s[1]); ok {
			t.Errorf("%d×%d no debería aceptarse", s[0], s[1])
		}
	}
}

func TestPosicionesEscaladas(t *testing.T) {
	// La caja del RUC (373,407 al 125 %) en pantallas al 100 % y al 150 %.
	if x, y := scaled(373, 0.8), scaled(407, 0.8); x != 298 || y != 326 {
		t.Errorf("al 100 %%: (%d,%d)", x, y)
	}
	if x, y := scaled(373, 1.2), scaled(407, 1.2); x != 448 || y != 488 {
		t.Errorf("al 150 %%: (%d,%d)", x, y)
	}
}
