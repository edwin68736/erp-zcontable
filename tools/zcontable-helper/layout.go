package main

import "math"

// La ventana de PLAME es de 800×600 «lógicos» (application.xml) y Windows la agranda según la escala de cada pantalla: 800×600 al
// 100 %, 1000×750 al 125 %, 1200×900 al 150 %... Las posiciones de plame_windows.go se midieron al 125 % (1000×750); en otra escala
// se multiplican por la misma proporción.
const (
	refW, refH = 1000, 750

	minScale, maxScale = 0.78, 4.1 // desde 100 % (0,8) hasta 500 % (4,0)
	aspectTol          = 0.03      // diferencia admitida entre la escala de ancho y la de alto
)

// plameScale dice por cuánto multiplicar las posiciones medidas para una ventana de wd×ht píxeles. ok es false si no tiene la forma
// de la ventana de PLAME (otra ventana, un tamaño a medio dibujar...): entonces no se hace clic en ningún lado.
func plameScale(wd, ht int) (float64, bool) {
	kx, ky := float64(wd)/refW, float64(ht)/refH
	if kx < minScale || kx > maxScale || math.Abs(kx-ky) > aspectTol {
		return 0, false
	}
	return kx, true
}

// scaled lleva una posición medida a la escala k.
func scaled(v int, k float64) int { return int(math.Round(float64(v) * k)) }
