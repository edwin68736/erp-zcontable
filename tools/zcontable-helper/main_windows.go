//go:build windows && amd64

// ZContable Helper: servicio local (solo 127.0.0.1) que permite al ERP abrir aplicaciones de escritorio de la PC, hoy PLAME.
//
// Uso:
//
//	ZContableHelper.exe             instala (copia en %LOCALAPPDATA%\ZContableHelper, inicia con Windows) y arranca
//	ZContableHelper.exe --serve     solo arranca el servicio (lo que ejecuta Windows al iniciar sesión)
//	ZContableHelper.exe --uninstall quita el inicio automático y detiene el servicio
//	ZContableHelper.exe --version
package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	listenAddr = "127.0.0.1:47831"
	exeName    = "ZContableHelper.exe"
	runKey     = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	runValue   = "ZContableHelper"
)

func messageBox(title, text string, flags uintptr) {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(title)
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags)
}

func installDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserHomeDir()
	}
	return filepath.Join(base, "ZContableHelper")
}

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return cmd
}

func stopOthers() {
	_ = hidden(exec.Command("taskkill", "/F", "/IM", exeName, "/FI", fmt.Sprintf("PID ne %d", os.Getpid()))).Run()
	time.Sleep(600 * time.Millisecond)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// install copia el programa a una carpeta del usuario, lo registra para iniciar con Windows (sin permisos de administrador) y lo arranca.
func install() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir := installDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(dir, exeName)
	if !strings.EqualFold(self, target) {
		stopOthers() // si ya había una versión corriendo, tiene el archivo abierto
		if err := copyFile(self, target); err != nil {
			return fmt.Errorf("no se pudo copiar el programa: %w", err)
		}
	}
	if out, err := hidden(exec.Command("reg", "add", runKey, "/v", runValue, "/t", "REG_SZ", "/d", `"`+target+`" --serve`, "/f")).CombinedOutput(); err != nil {
		return fmt.Errorf("no se pudo registrar el inicio automático: %v %s", err, strings.TrimSpace(string(out)))
	}
	cmd := exec.Command(target, "--serve")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | 0x00000008 | 0x00000200} // sin consola, separado de este proceso
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("no se pudo iniciar el servicio: %w", err)
	}
	return nil
}

func uninstall() error {
	stopOthers()
	_ = hidden(exec.Command("reg", "delete", runKey, "/v", runValue, "/f")).Run()
	_ = os.RemoveAll(installDir())
	return nil
}

// singleInstance evita dos servicios a la vez (el segundo no podría abrir el puerto de todos modos).
func singleInstance() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\ZContableHelperSingleton`)
	h, _, err := kernel32.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return true
	}
	return !errors.Is(err, syscall.ERROR_ALREADY_EXISTS)
}

func serve() error {
	if !singleInstance() {
		return nil
	}
	if dir := installDir(); os.MkdirAll(dir, 0o755) == nil {
		if f, err := os.OpenFile(filepath.Join(dir, "helper.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			log.SetOutput(f) // nunca se registran RUC ni claves
		}
	}
	origins := append([]string{}, DefaultOrigins...)
	if extra := os.Getenv("ZCONTABLE_HELPER_ORIGINS"); extra != "" {
		origins = append(origins, strings.Split(extra, ",")...)
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	log.Printf("ZContable Helper %s escuchando en %s", Version, listenAddr)
	srv := &http.Server{Handler: NewServer(newAutomator(), origins), ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

func main() {
	arg := ""
	if len(os.Args) > 1 {
		arg = strings.ToLower(os.Args[1])
	}
	switch arg {
	case "--serve":
		if err := serve(); err != nil {
			log.Printf("error: %v", err)
			os.Exit(1)
		}
	case "--uninstall":
		_ = uninstall()
		messageBox("ZContable Helper", "El auxiliar de ZContable se desinstaló.", 0x40)
	case "--version", "-v":
		messageBox("ZContable Helper", "Versión "+Version, 0x40)
	default:
		if err := install(); err != nil {
			messageBox("ZContable Helper", "No se pudo instalar:\n"+err.Error(), 0x10)
			os.Exit(1)
		}
		messageBox("ZContable Helper", "Listo: el auxiliar de ZContable quedó instalado y se iniciará solo con Windows.\n\nYa puede usar el botón PLAME de «Claves SOL».", 0x40)
	}
}
