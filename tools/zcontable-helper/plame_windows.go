//go:build windows && amd64

package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// PLAME (PDT 601) es una aplicación Adobe AIR: su pantalla es Flash y no expone controles que otro programa pueda leer. Por eso se
// maneja como lo haría una persona: se abre, se mira qué pantalla es por el color de unos puntos, y se escribe con mouse y teclado.
// Las posiciones salen de medir la ventana de PLAME V.4.7 al 125 % (1000×750) y se ajustan a la escala de cada pantalla (layout.go);
// si SUNAT publica otra versión con otra pantalla, solo hay que remedir estos números.
const (
	// Pantalla de acceso («Registrese: Con Clave Sol»).
	radioConClaveX, radioConClaveY = 221, 325
	rucX, rucY                     = 373, 407
	usuarioX, usuarioY             = 373, 443
	claveX, claveY                 = 373, 480
	accederX, accederY             = 331, 538

	// Punto de las cajas libre de texto (cerca de su borde derecho), para reconocer la pantalla de acceso con o sin datos escritos.
	loginProbeX = 428

	// Pantalla de bienvenida («Ingresar al PDT»).
	ingresarX, ingresarY = 743, 417
)

var plameTitlePrefix = "PDT PLAME"

type screenState int

const (
	stateUnknown screenState = iota
	stateLogin
	stateWelcome
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pEnumWindows        = user32.NewProc("EnumWindows")
	pIsWindowVisible    = user32.NewProc("IsWindowVisible")
	pGetWindowTextW     = user32.NewProc("GetWindowTextW")
	pGetWindowRect      = user32.NewProc("GetWindowRect")
	pIsIconic           = user32.NewProc("IsIconic")
	pShowWindow         = user32.NewProc("ShowWindow")
	pGetForegroundWnd   = user32.NewProc("GetForegroundWindow")
	pSetForegroundWnd   = user32.NewProc("SetForegroundWindow")
	pBringWindowToTop   = user32.NewProc("BringWindowToTop")
	pGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput  = user32.NewProc("AttachThreadInput")
	pSetCursorPos       = user32.NewProc("SetCursorPos")
	pGetCursorPos       = user32.NewProc("GetCursorPos")
	pMouseEvent         = user32.NewProc("mouse_event")
	pSendInput          = user32.NewProc("SendInput")
	pGetDC              = user32.NewProc("GetDC")
	pReleaseDC          = user32.NewProc("ReleaseDC")
	pSetProcessDPIAware = user32.NewProc("SetProcessDPIAware")
	pSetDpiContext      = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetPixel           = gdi32.NewProc("GetPixel")
	pGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")
)

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }

// keyInput es INPUT de Win32 para teclado en 64 bits (40 bytes).
type keyInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

type winAutomator struct {
	mu sync.Mutex
}

func newAutomator() Automator {
	setDPIAware() // coordenadas reales de pantalla, sin escalar
	return &winAutomator{}
}

// setDPIAware pide ver cada monitor en sus píxeles reales (importa con dos pantallas de distinta escala). En un Windows antiguo
// sin esa opción se usa la anterior, que solo es exacta en la pantalla principal.
func setDPIAware() {
	const perMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	if pSetDpiContext.Find() == nil {
		if r, _, _ := pSetDpiContext.Call(perMonitorAwareV2); r != 0 {
			return
		}
	}
	pSetProcessDPIAware.Call()
}

func hr(status int, code, msg string) error { return herr(status, code, msg) }

// --- PLAME instalado ---

func plameCandidates() []string {
	var c []string
	if v := os.Getenv("ZCONTABLE_PLAME_EXE"); v != "" {
		c = append(c, v)
	}
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"), `C:\Program Files (x86)`, `C:\Program Files`} {
		if base != "" {
			c = append(c, filepath.Join(base, "PLAME", "PDT_PLAME", "PDT_PLAME.exe"))
		}
	}
	return c
}

func findPlameExe() (string, bool) {
	for _, p := range plameCandidates() {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	return "", false
}

func (w *winAutomator) PlameInfo() (bool, string) {
	p, ok := findPlameExe()
	return ok, p
}

// --- ventanas ---

var (
	enumFound  uintptr
	enumPrefix string
	enumCb     = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if v, _, _ := pIsWindowVisible.Call(h); v == 0 {
			return 1
		}
		if strings.HasPrefix(windowTitle(h), enumPrefix) {
			enumFound = h
			return 0
		}
		return 1
	})
)

func windowTitle(h uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

// findPlameWindow devuelve la ventana principal de PLAME (0 si no está abierta). Debe llamarse con w.mu tomado.
func findPlameWindow() uintptr {
	enumFound, enumPrefix = 0, plameTitlePrefix
	pEnumWindows.Call(enumCb, 0)
	return enumFound
}

func windowRect(h uintptr) rect {
	var r rect
	pGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	return r
}

func foreground() uintptr { h, _, _ := pGetForegroundWnd.Call(); return h }

// bringToFront trae PLAME al frente. Windows no deja que un proceso de fondo robe el foco, así que se conecta un instante a la
// entrada del hilo que lo tiene (truco habitual) antes de pedirlo.
func bringToFront(h uintptr) bool {
	if v, _, _ := pIsIconic.Call(h); v != 0 {
		pShowWindow.Call(h, 9) // SW_RESTORE
		time.Sleep(300 * time.Millisecond)
	}
	for i := 0; i < 4; i++ {
		if foreground() == h {
			return true
		}
		fg := foreground()
		cur, _, _ := pGetCurrentThreadID.Call()
		fgTid, _, _ := pGetWindowThreadPID.Call(fg, 0)
		attached := false
		if fgTid != 0 && fgTid != cur {
			r, _, _ := pAttachThreadInput.Call(cur, fgTid, 1)
			attached = r != 0
		}
		pBringWindowToTop.Call(h)
		pSetForegroundWnd.Call(h)
		if attached {
			pAttachThreadInput.Call(cur, fgTid, 0)
		}
		time.Sleep(250 * time.Millisecond)
	}
	return foreground() == h
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func ctxErr(ctx context.Context) error {
	if ctx.Err() == context.DeadlineExceeded {
		return hr(http.StatusGatewayTimeout, "timeout", "PLAME tardó demasiado en abrirse. Inténtelo de nuevo o ábralo a mano.")
	}
	return hr(http.StatusRequestTimeout, "cancelled", "Se canceló la apertura de PLAME.")
}

// --- lectura de pantalla ---

func pixel(hdc uintptr, x, y int32) (r, g, b int) {
	c, _, _ := pGetPixel.Call(hdc, uintptr(x), uintptr(y))
	if uint32(c) == 0xFFFFFFFF {
		return -1, -1, -1
	}
	return int(c & 0xFF), int(c >> 8 & 0xFF), int(c >> 16 & 0xFF)
}

func near(r, g, b, wr, wg, wb, tol int) bool {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return r >= 0 && abs(r-wr) <= tol && abs(g-wg) <= tol && abs(b-wb) <= tol
}

// classify mira unos puntos de la ventana: en el acceso las tres cajas (RUC, usuario, clave) son blancas puras; en la bienvenida
// hay un panel azul a la derecha y el botón «Ingresar al PDT».
func classify(rc rect, k float64) screenState {
	hdc, _, _ := pGetDC.Call(0)
	if hdc == 0 {
		return stateUnknown
	}
	defer pReleaseDC.Call(0, hdc)
	px := func(x, y int) (int, int, int) { return pixel(hdc, rc.L+int32(scaled(x, k)), rc.T+int32(scaled(y, k))) }

	white := 0
	for _, y := range []int{rucY, usuarioY, claveY} {
		r, g, b := px(loginProbeX, y)
		if r >= 250 && g >= 250 && b >= 250 {
			white++
		}
	}
	if white == 3 {
		return stateLogin
	}
	pr, pg, pb := px(700, 300)
	br, bg, bb := px(ingresarX, 405)
	if near(pr, pg, pb, 42, 95, 146, 14) && near(br, bg, bb, 91, 161, 216, 30) {
		return stateWelcome
	}
	return stateUnknown
}

// --- mouse y teclado ---

func click(x, y int32) {
	pSetCursorPos.Call(uintptr(x), uintptr(y))
	time.Sleep(25 * time.Millisecond)
	pMouseEvent.Call(2, 0, 0, 0, 0) // izquierdo abajo
	time.Sleep(15 * time.Millisecond)
	pMouseEvent.Call(4, 0, 0, 0, 0) // izquierdo arriba
	time.Sleep(50 * time.Millisecond)
}

func sendKey(vk, scan uint16, flags uint32) {
	in := keyInput{typ: 1, vk: vk, scan: scan, flags: flags}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func tap(vk uint16) {
	sendKey(vk, 0, 0)
	sendKey(vk, 0, 2)
	time.Sleep(25 * time.Millisecond)
}

func selectAllAndDelete() {
	sendKey(0x11, 0, 0) // Ctrl
	sendKey(0x41, 0, 0) // A
	sendKey(0x41, 0, 2)
	sendKey(0x11, 0, 2)
	time.Sleep(25 * time.Millisecond)
	tap(0x2E) // Supr
}

// typeText escribe todo el texto en una sola orden al sistema (todas las teclas juntas): el campo lo recibe de golpe y no se ve
// «escribir» letra por letra. No usa el portapapeles: la clave quedaría en su historial.
func typeText(s string) {
	units := utf16.Encode([]rune(s))
	if len(units) == 0 {
		return
	}
	in := make([]keyInput, 0, len(units)*2)
	for _, u := range units {
		in = append(in,
			keyInput{typ: 1, scan: u, flags: 4},     // KEYEVENTF_UNICODE
			keyInput{typ: 1, scan: u, flags: 4 | 2}, // ...|KEYUP
		)
	}
	pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	time.Sleep(40 * time.Millisecond)
}

// --- apertura ---

func (w *winAutomator) OpenPlame(ctx context.Context, c Creds) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	runtime.LockOSThread() // AttachThreadInput trabaja con el hilo del sistema operativo
	defer runtime.UnlockOSThread()

	exe, ok := findPlameExe()
	if !ok {
		return hr(http.StatusNotFound, "plame_not_installed", "PLAME no está instalado en esta PC (no se encontró PDT_PLAME.exe).")
	}

	var cur point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&cur)))
	defer pSetCursorPos.Call(uintptr(cur.X), uintptr(cur.Y)) // deja el mouse donde estaba

	h := findPlameWindow()
	if h == 0 {
		cmd := exec.Command(exe)
		cmd.Dir = filepath.Dir(exe)
		if err := cmd.Start(); err != nil {
			return hr(http.StatusInternalServerError, "launch_failed", "No se pudo iniciar PLAME: "+err.Error())
		}
		go cmd.Wait()
		for h == 0 {
			if err := sleepCtx(ctx, 500*time.Millisecond); err != nil {
				return ctxErr(ctx)
			}
			h = findPlameWindow()
		}
		// La ventana ya existe pero aún está dibujando; se espera a que se estabilice en el bucle de abajo.
	}

	// 1) Llegar a la pantalla de acceso (saltando la bienvenida si hace falta).
	var prev screenState = -1
	stable, tries := 0, 0
	start := time.Now()
	deadline := start.Add(60 * time.Second)
	var unknownSince time.Time
	for {
		if ctx.Err() != nil {
			return ctxErr(ctx)
		}
		if findPlameWindow() != h {
			if h = findPlameWindow(); h == 0 { // se cerró (p. ej. el usuario salió)
				return hr(http.StatusConflict, "closed", "PLAME se cerró mientras se abría.")
			}
		}
		if !bringToFront(h) {
			return hr(http.StatusConflict, "no_focus", "No se pudo traer PLAME al frente. Haga clic en su ventana e inténtelo de nuevo.")
		}
		rc := windowRect(h)
		wd, ht := int(rc.R-rc.L), int(rc.B-rc.T)
		k, ok := plameScale(wd, ht)
		if !ok {
			pShowWindow.Call(h, 9)
			if tries++; tries > 6 {
				log.Printf("plame: ventana de tamaño inesperado %d×%d", wd, ht)
				return hr(http.StatusConflict, "layout", fmt.Sprintf("La ventana de PLAME tiene un tamaño inesperado (%d×%d). Restáurela a su tamaño normal e inténtelo de nuevo.", wd, ht))
			}
			if err := sleepCtx(ctx, 400*time.Millisecond); err != nil {
				return ctxErr(ctx)
			}
			continue
		}

		st := classify(rc, k)
		if st == prev {
			stable++
		} else {
			prev, stable = st, 1
		}
		if stable >= 2 {
			if st == stateLogin {
				break
			}
			if st == stateWelcome {
				click(rc.L+int32(scaled(ingresarX, k)), rc.T+int32(scaled(ingresarY, k)))
				prev, stable = -1, 0
				if err := sleepCtx(ctx, 700*time.Millisecond); err != nil {
					return ctxErr(ctx)
				}
				continue
			}
		}
		if st == stateUnknown {
			if unknownSince.IsZero() {
				unknownSince = time.Now()
			}
		} else {
			unknownSince = time.Time{}
		}
		// Recién abierto, PLAME puede mostrar un rato una ventana en blanco; si lleva 20 s sin ser ninguna pantalla conocida, hay
		// otra cosa en pantalla (una sesión ya iniciada, un aviso...) y no se toca nada.
		if st == stateUnknown && time.Since(unknownSince) > 20*time.Second || time.Now().After(deadline) {
			if st == stateUnknown {
				return hr(http.StatusConflict, "screen_unknown", "PLAME ya está abierto pero no en la pantalla de acceso (¿hay una sesión o un aviso abierto?). Ciérrelo e inténtelo de nuevo.")
			}
			return hr(http.StatusGatewayTimeout, "timeout", "PLAME tardó demasiado en mostrar la pantalla de acceso.")
		}
		if err := sleepCtx(ctx, 400*time.Millisecond); err != nil {
			return ctxErr(ctx)
		}
	}

	// 2) Escribir los datos. Antes de cada paso se confirma que PLAME sigue al frente: si el usuario cambió de ventana, no se
	// escribe en otra aplicación.
	rc := windowRect(h)
	k, ok := plameScale(int(rc.R-rc.L), int(rc.B-rc.T))
	if !ok {
		return hr(http.StatusConflict, "screen_changed", "La ventana de PLAME cambió de tamaño antes de escribir los datos.")
	}
	log.Printf("plame: ventana %d×%d (escala %.2f)", rc.R-rc.L, rc.B-rc.T, k)
	clickAt := func(x, y int) { click(rc.L+int32(scaled(x, k)), rc.T+int32(scaled(y, k))) }
	step := func(f func()) error {
		if foreground() != h {
			return hr(http.StatusConflict, "interrupted", "Se interrumpió porque cambió de ventana mientras se escribían los datos. Inténtelo de nuevo sin tocar el teclado ni el mouse.")
		}
		f()
		return nil
	}
	field := func(x, y int, text string) error {
		return step(func() {
			clickAt(x, y)
			selectAllAndDelete()
			typeText(text)
		})
	}
	steps := []func() error{
		func() error { return step(func() { clickAt(radioConClaveX, radioConClaveY) }) }, // «Con Clave Sol»
		func() error { return field(rucX, rucY, c.RUC) },
		func() error { return field(usuarioX, usuarioY, c.User) },
		func() error { return field(claveX, claveY, c.Pass) },
		func() error {
			// Que la pantalla siga siendo la de acceso antes de pulsar Acceder.
			if classify(rc, k) != stateLogin {
				return hr(http.StatusConflict, "screen_changed", "La pantalla de PLAME cambió antes de pulsar Acceder.")
			}
			if os.Getenv("ZCONTABLE_HELPER_DRYRUN") == "1" { // solo para pruebas: escribe los datos pero no pulsa Acceder
				return nil
			}
			return step(func() { clickAt(accederX, accederY) })
		},
	}
	for _, s := range steps {
		if ctx.Err() != nil {
			return ctxErr(ctx)
		}
		if err := s(); err != nil {
			return err
		}
	}
	return nil
}
