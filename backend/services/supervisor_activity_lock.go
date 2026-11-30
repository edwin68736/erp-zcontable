package services

// Bloqueo de una actividad: con la empresa SUSPENDIDA en el periodo (vale para todas las actividades) o marcada «No
// corresponde» en esa actividad («sin planilla» en PDT 601) no se carga, borra, revisa ni registra nada. Es la única regla:
// todo camino que escriba sobre una actividad debe pasar por acá.

import (
	"errors"

	"miappfiber/database"
	"miappfiber/models"
)

var errSuspendedLocked = errors.New("esta empresa está suspendida en este periodo; no se puede cargar ni registrar nada (quite la suspensión para continuar)")

func controlSuspended(controlID uint) bool {
	var n int64
	_ = database.DB.Model(&models.SupervisorMonthlyControl{}).Where("id = ? AND suspendida = ?", controlID, true).Count(&n).Error
	return n > 0
}

// activityLock por qué no se puede registrar nada en la actividad de ese control (nil = se puede). activity vacío = solo
// mira la suspensión.
func activityLock(controlID uint, activity string) error {
	if controlSuspended(controlID) {
		return errSuspendedLocked
	}
	switch {
	case activity == models.SupervisorDeclPDT601:
		var n int64
		_ = database.DB.Model(&models.SupervisorPdt601Planilla{}).Where("monthly_control_id = ? AND sin_planilla = ?", controlID, true).Count(&n).Error
		if n > 0 {
			return errNotApplicableLocked
		}
	case isDetraccionesDeclarationType(activity):
		if declarationNotApplicable(controlID, models.SupervisorDeclDetracciones) {
			return errNotApplicableLocked
		}
	case IsNotApplicableActivity(activity):
		if declarationNotApplicable(controlID, activity) {
			return errNotApplicableLocked
		}
	}
	return nil
}

// EnsureDeclarationUnlocked la declaración admite cargas y cambios.
func (s *SupervisorService) EnsureDeclarationUnlocked(declarationID uint) error {
	var d models.SupervisorDeclaration
	if err := database.DB.Select("monthly_control_id", "declaration_type").First(&d, declarationID).Error; err != nil {
		return errors.New("declaración no encontrada")
	}
	return activityLock(d.MonthlyControlID, d.DeclarationType)
}

// EnsureAttachmentTargetUnlocked para cargar o borrar un adjunto: vale la declaración y, si se indica, el control.
func (s *SupervisorService) EnsureAttachmentTargetUnlocked(controlID, declarationID uint) error {
	if controlID > 0 && controlSuspended(controlID) {
		return errSuspendedLocked
	}
	if declarationID > 0 {
		return s.EnsureDeclarationUnlocked(declarationID)
	}
	return nil
}

// ensureNotSuspended la declaración no es de una empresa suspendida. Reabrir usa solo esto: hace falta para corregir.
func ensureNotSuspended(declarationID uint) error {
	var d models.SupervisorDeclaration
	if err := database.DB.Select("monthly_control_id").First(&d, declarationID).Error; err != nil {
		return err
	}
	if controlSuspended(d.MonthlyControlID) {
		return errSuspendedLocked
	}
	return nil
}
