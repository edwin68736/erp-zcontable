package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// managerBirthLayout formato de la fecha de nacimiento del gerente (solo día, sin hora).
const managerBirthLayout = "2006-01-02"

// formatManagerBirth devuelve YYYY-MM-DD o "" si no hay fecha.
func formatManagerBirth(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format(managerBirthLayout)
}

// parseManagerBirth valida y convierte la fecha de nacimiento. "" = borrar la fecha (nil).
func parseManagerBirth(raw string, today time.Time) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation(managerBirthLayout, raw, time.Local)
	if err != nil {
		return nil, fmt.Errorf("la fecha de nacimiento no es válida (use AAAA-MM-DD)")
	}
	if t.Year() < 1900 {
		return nil, fmt.Errorf("la fecha de nacimiento no es válida")
	}
	if t.After(today) {
		return nil, fmt.Errorf("la fecha de nacimiento no puede ser futura")
	}
	return &t, nil
}

// UpdateManager guarda el gerente de la empresa y su fecha de nacimiento (AAAA-MM-DD; vacía = quitarla). Solo empresas
// del estudio activas y dentro del alcance de quien consulta. Devuelve los valores guardados.
func (s *CompanyAccessCredentialService) UpdateManager(companyID uint, name, birth string, allowed []uint) (string, string, error) {
	if err := s.companyInScope(companyID, allowed); err != nil {
		return "", "", err
	}
	name = strings.TrimSpace(name)
	if len([]rune(name)) > 255 {
		return "", "", fmt.Errorf("el nombre del gerente es demasiado largo")
	}
	date, err := parseManagerBirth(birth, time.Now())
	if err != nil {
		return "", "", err
	}
	var company models.Company
	if err := database.DB.Where("id = ? AND client_type = ? AND status = ?", companyID, models.CompanyClientTypeEstudio, "activo").
		First(&company).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", "", fmt.Errorf("empresa no encontrada")
		}
		return "", "", err
	}
	// Map para que una fecha nula se guarde como NULL (Updates con struct ignoraría los valores vacíos).
	if err := database.DB.Model(&models.Company{}).Where("id = ?", companyID).
		Updates(map[string]any{"manager_name": name, "manager_birth_date": date}).Error; err != nil {
		return "", "", err
	}
	return name, formatManagerBirth(date), nil
}
