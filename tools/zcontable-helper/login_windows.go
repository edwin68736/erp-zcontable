//go:build windows && amd64

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// detach separa el navegador del auxiliar: sigue abierto aunque el auxiliar se reinicie.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
}

// browserCandidates: Chrome y Edge en sus rutas habituales (ZCONTABLE_BROWSER fuerza uno).
func browserCandidates() []struct{ name, path string } {
	var c []struct{ name, path string }
	if v := os.Getenv("ZCONTABLE_BROWSER"); v != "" {
		c = append(c, struct{ name, path string }{"Navegador", v})
	}
	roots := []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramW6432"), os.Getenv("LOCALAPPDATA")}
	for _, base := range roots {
		if base != "" {
			c = append(c, struct{ name, path string }{"Chrome", filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe")})
		}
	}
	for _, base := range roots {
		if base != "" {
			c = append(c, struct{ name, path string }{"Edge", filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")})
		}
	}
	return c
}

func findBrowser() (name, path string) {
	for _, b := range browserCandidates() {
		if st, err := os.Stat(b.path); err == nil && !st.IsDir() {
			return b.name, b.path
		}
	}
	return "", ""
}

func (w *winAutomator) BrowserInfo() (string, string) { return findBrowser() }

// OpenLogin abre el sitio en el navegador de ZContable y entra con el usuario y la contraseña.
func (w *winAutomator) OpenLogin(ctx context.Context, job LoginJob) (LoginResult, error) {
	_, exe := findBrowser()
	if exe == "" {
		return LoginResult{}, herr(404, "browser_not_installed", "No se encontró Chrome ni Edge en esta PC.")
	}
	cfg := browserCfg{exe: exe, profile: filepath.Join(installDir(), "browser-profile"), headless: os.Getenv("ZCONTABLE_BROWSER_HEADLESS") == "1"}
	return openLoginInBrowser(ctx, cfg, job)
}
