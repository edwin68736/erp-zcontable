package kernel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrStoreDisabled no hay carpeta privada configurada.
var ErrStoreDisabled = errors.New("almacenamiento privado no configurado")

// PrivateStore guarda archivos del módulo en una carpeta que el servidor NUNCA sirve como estática. Los nombres son rutas
// relativas internas («settlements/12/340.pdf»): jamás vienen del cliente, y aun así se validan para que no puedan salir de
// la carpeta (sin «..», sin rutas absolutas, sin unidades de disco).
type PrivateStore struct{ root string }

// NewPrivateStore root vacío = deshabilitado.
func NewPrivateStore(root string) *PrivateStore {
	return &PrivateStore{root: strings.TrimSpace(root)}
}

// Enabled true si hay carpeta configurada.
func (s *PrivateStore) Enabled() bool { return s != nil && s.root != "" }

func (s *PrivateStore) resolve(rel string) (string, error) {
	if !s.Enabled() {
		return "", ErrStoreDisabled
	}
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, ":") || strings.Contains(rel, "\\") {
		return "", fmt.Errorf("ruta privada no válida")
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("ruta privada no válida")
		}
	}
	return filepath.Join(s.root, filepath.FromSlash(rel)), nil
}

// Save escribe el archivo de forma atómica (archivo temporal + renombrar), creando las carpetas necesarias.
func (s *PrivateStore) Save(rel string, data []byte) error {
	full, err := s.resolve(rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, full); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// Read lee el archivo; devuelve un error que satisface os.IsNotExist si no existe.
func (s *PrivateStore) Read(rel string) ([]byte, error) {
	full, err := s.resolve(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

// Remove borra el archivo (no es error que no exista).
func (s *PrivateStore) Remove(rel string) error {
	full, err := s.resolve(rel)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ReadPublicImage lee una imagen que el ERP guardó en su carpeta pública (logo del estudio, QR de pagos: firm_config guarda
// «/storage/firm/logo_x.png»). Solo acepta rutas bajo «/storage/» y las resuelve dentro de storagePath; cualquier otra cosa
// (URL externa, «..») devuelve nil: el PDF sale sin la imagen en vez de fallar.
func ReadPublicImage(storagePath, urlPath string) []byte {
	storagePath = strings.TrimSpace(storagePath)
	u := strings.TrimSpace(urlPath)
	if storagePath == "" || !strings.HasPrefix(u, "/storage/") {
		return nil
	}
	rel := strings.TrimPrefix(u, "/storage/")
	if i := strings.IndexAny(rel, "?#"); i >= 0 {
		rel = rel[:i]
	}
	st := &PrivateStore{root: storagePath}
	data, err := st.Read(rel)
	if err != nil || len(data) > 8<<20 {
		return nil
	}
	return data
}
