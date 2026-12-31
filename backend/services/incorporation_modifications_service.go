package services

import (
	"strings"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Constitución de empresas, fase 4 — Modificaciones (plan MF): trámites sobre una empresa ya constituida.
// A diferencia de la constitución, la empresa del ERP es obligatoria desde el inicio (de ella salen razón social y RUC),
// no hay capital ni tipo de sociedad que definir, y los derechos de terceros se cobran aparte, al costo (D5).

// IncorporationProcedures trámites de la lista de la hoja MODIFICACIONES: los 11 de la lista y los 3 que el estudio escribía a mano.
var IncorporationProcedures = []string{
	"Transformación", "Cambio de gerente", "Aumento de objeto social", "Aumento de capital", "Ampliación de facultades",
	"Aumento de socios", "Varios actos", "Donación de acciones", "Cambio de razón social", "Liquidación", "Reducción de capital",
	"Modificación de objeto social", "Nombramiento de apoderado", "Transferencia de titular gerente",
}

// SeedIncorporationModifications deja el plan MF listo: tipo «modificación» y, si aún no tiene etapas, el recorrido de la hoja
// MODIFICACIONES. Es idempotente y solo siembra las etapas una vez (después se pueden ajustar como datos).
func SeedIncorporationModifications(db *gorm.DB) error {
	var plan models.IncorporationPlan
	if err := db.Where("code = ?", "MF").First(&plan).Error; err != nil {
		return nil // instalación sin plan MF: nada que sembrar
	}
	if plan.Kind != models.IncorporationKindModificacion {
		if err := db.Model(&plan).Update("kind", models.IncorporationKindModificacion).Error; err != nil {
			return err
		}
	}
	var n int64
	if err := db.Model(&models.IncorporationStageDef{}).Where("plan_id = ?", plan.ID).Count(&n).Error; err != nil || n > 0 {
		return err
	}
	st := func(o ...string) []string { return o }
	defs := []models.IncorporationStageDef{
		{Key: "tramite", Name: "Trámite", Kind: models.StageKindStatus, Options: IncorporationProcedures, Required: true},
		{Key: "requisitos", Name: "Requisitos", Kind: models.StageKindStatus, Options: st("PENDIENTE", "EN PROCESO", "OK")},
		{Key: "minuta", Name: "Minuta", Kind: models.StageKindStatus, Options: st("PENDIENTE", "EN PROCESO", "OK")},
		{Key: "documentos_firmados", Name: "Documentos firmados", Kind: models.StageKindStatus, Options: st("PENDIENTE", "OK")},
		{Key: "costo_notaria", Name: "Costo de notaría", Kind: models.StageKindNumber},
		{Key: "pago_notaria", Name: "Pago notaría", Kind: models.StageKindStatus, Options: st("PENDIENTE", "OK")},
		{Key: "titulo", Name: "N.º de título", Kind: models.StageKindText},
		{Key: "aprobado_rrpp", Name: "Aprobado RRPP", Kind: models.StageKindStatus, Options: st("PENDIENTE", "OBSERVADO", "LIQUIDADO", "REINGRESADO", "OK")},
		{Key: "n_escritura", Name: "N.º de escritura", Kind: models.StageKindText},
		{Key: "testimonio", Name: "Entrega de testimonio", Kind: models.StageKindStatus, Options: st("SOLICITADO", "EN OFICINA", "ENTREGADO")},
		{Key: "libro_actas", Name: "Regreso del libro de actas", Kind: models.StageKindStatus, Options: st("PENDIENTE", "OK")},
		{Key: "fecha_finalizacion", Name: "Fecha de finalización", Kind: models.StageKindDate, Field: "finished_at"},
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for i := range defs {
			defs[i].PlanID, defs[i].Sort, defs[i].Active = plan.ID, (i+1)*10, true
			if err := tx.Create(&defs[i]).Error; err != nil {
				return err
			}
		}
		return tx.Model(&plan).Update("active", true).Error
	})
}

// IncorporationCompanyLookupDTO empresa del ERP vista desde Administración: solo lo necesario para elegirla.
type IncorporationCompanyLookupDTO struct {
	ID           uint   `json:"id"`
	RUC          string `json:"ruc"`
	BusinessName string `json:"business_name"`
	ClientType   string `json:"client_type"`
}

// CompanyLookup busca empresas por RUC o razón social para enlazarlas a un expediente. Es el buscador del módulo: las personas de
// Administración no necesitan (ni tienen) el permiso de ver el listado de empresas de Contabilidad, y aquí solo ven RUC y nombre.
func (s *IncorporationService) CompanyLookup(q string) ([]IncorporationCompanyLookupDTO, error) {
	q = strings.TrimSpace(q)
	if len([]rune(q)) < 2 {
		return []IncorporationCompanyLookupDTO{}, nil
	}
	like := "%" + escapeLike(q) + "%"
	var cs []models.Company
	if err := database.DB.Select("id, ruc, business_name, client_type").Where("ruc LIKE ? OR business_name LIKE ?", like, like).
		Order("business_name ASC").Limit(20).Find(&cs).Error; err != nil {
		return nil, err
	}
	out := make([]IncorporationCompanyLookupDTO, 0, len(cs))
	for _, c := range cs {
		out = append(out, IncorporationCompanyLookupDTO{ID: c.ID, RUC: c.RUC, BusinessName: c.BusinessName, ClientType: c.ClientType})
	}
	return out, nil
}
