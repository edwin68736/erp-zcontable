package services

import (
	"miappfiber/models"

	"gorm.io/gorm"
)

// Constitución de empresas, fase 6 — Corte: habilita los planes de constitución que faltaban (Plan Socio, Independiente
// Arequipa e Independiente Lima) con el recorrido de su hoja del Excel (sección 3.1 del diseño), para poder cargar los
// expedientes en curso el día del corte. Las etapas son datos: después se pueden ajustar sin tocar código.

// incPlanStages recorrido de cada plan. «titulo» y «aprobado_rrpp» conservan su clave: las usa el seguimiento SUNARP.
func incPlanStages(code string) []models.IncorporationStageDef {
	st := func(o ...string) []string { return o }
	status := func(key, name string, opts ...string) models.IncorporationStageDef {
		return models.IncorporationStageDef{Key: key, Name: name, Kind: models.StageKindStatus, Options: opts}
	}
	text := func(key, name string) models.IncorporationStageDef {
		return models.IncorporationStageDef{Key: key, Name: name, Kind: models.StageKindText}
	}
	date := func(key, name string) models.IncorporationStageDef {
		return models.IncorporationStageDef{Key: key, Name: name, Kind: models.StageKindDate}
	}
	capital := models.IncorporationStageDef{Key: "capital", Name: "Monto de capital", Kind: models.StageKindNumber, Field: "capital"}
	ruc := models.IncorporationStageDef{Key: "ruc", Name: "RUC", Kind: models.StageKindText, Field: "ruc"}
	finished := models.IncorporationStageDef{Key: "fecha_finalizacion", Name: "Fecha de finalización", Kind: models.StageKindDate, Field: "finished_at"}
	reserva := status("reserva_nombre", "Reserva de nombre", "PENDIENTE", "OBSERVADO", "REINGRESADO", "OK")
	objeto := status("objeto_social", "Objeto social", "PENDIENTE", "EN PROCESO", "ENVIADO", "PENDIENTE CONFIRMACION", "OK")
	pagoNotaria := status("pago_notaria", "Pago notaría", "PENDIENTE", "OK")
	presentacion := date("fecha_presentacion", "Presentación SUNARP")
	titulo := text("titulo", "N.º de título")
	inscrito := status("aprobado_rrpp", "Inscrito SUNARP", "PENDIENTE", "OBSERVADO", "LIQUIDADO", "REINGRESADO", "OK")
	socio := []models.IncorporationStageDef{
		text("n_solicitud", "N.º de solicitud"), reserva, objeto,
		status("documentos", "Documentos y declaraciones", "PENDIENTE", "EN PROCESO", "OK"), date("doc_listo", "Documentos listos (fecha)"),
		status("firma", "Firma", "PENDIENTE", "OK"),
		status("acto_constitutivo", "Acto constitutivo", "PENDIENTE", "BORRADOR ENVIADO", "ENVIADO", "OK"),
		capital, pagoNotaria, date("fecha_pago_notaria", "Pago notaría (fecha)"), status("expediente_notaria", "Expediente notaría", "PENDIENTE", "OK"),
		presentacion, titulo, inscrito, ruc,
	}
	switch code {
	case "ZS":
		socio = append(socio, status("contrato_contable", "Contrato contable", "PENDIENTE", "FIRMO", "CAMBIO PLAN", "DESISTIO"), finished)
		return socio
	case "ZI":
		return append(socio, status("testimonio", "Testimonio", st("SOLICITADO", "EN OFICINA", "ENTREGADO")...), finished)
	case "ZL":
		return []models.IncorporationStageDef{
			text("n_solicitud", "N.º de solicitud"), reserva, objeto,
			status("ficha_solicitud", "Ficha de solicitud completa", "PENDIENTE", "EN PROCESO", "OK"),
			status("docs_notaria", "Docs enviados a notaría", "PENDIENTE", "OK"),
			capital, pagoNotaria, text("kardex", "N.º de kárdex"),
			status("firma_ac", "Firma del acto constitutivo", "PENDIENTE", "OK"),
			presentacion, titulo, inscrito, ruc, finished,
		}
	}
	return nil
}

// SeedIncorporationPlans habilita ZS, ZI y ZL: si el plan existe y no tiene etapas, las crea y lo activa. Es idempotente
// y no toca un plan que ya tenga etapas (el estudio pudo ajustarlas).
func SeedIncorporationPlans(db *gorm.DB) error {
	for _, code := range []string{"ZS", "ZI", "ZL"} {
		var plan models.IncorporationPlan
		if err := db.Where("code = ?", code).First(&plan).Error; err != nil {
			continue // instalación sin ese plan: nada que sembrar
		}
		var n int64
		if err := db.Model(&models.IncorporationStageDef{}).Where("plan_id = ?", plan.ID).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		defs := incPlanStages(code)
		err := db.Transaction(func(tx *gorm.DB) error {
			for i := range defs {
				defs[i].PlanID, defs[i].Sort, defs[i].Active = plan.ID, (i+1)*10, true
				if err := tx.Create(&defs[i]).Error; err != nil {
					return err
				}
			}
			return tx.Model(&plan).Update("active", true).Error
		})
		if err != nil {
			return err
		}
	}
	return nil
}
