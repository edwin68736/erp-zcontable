package database

import (
	"fmt"

	clientstore "miappfiber/clientapi/store"
	"miappfiber/config"
	"miappfiber/models"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func Connect() error {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		config.AppConfig.DBUser,
		config.AppConfig.DBPassword,
		config.AppConfig.DBHost,
		config.AppConfig.DBPort,
		config.AppConfig.DBName,
	)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		// Solo consultas lentas (>200 ms) y errores. Con Info se escribía CADA consulta en el registro: decenas de miles de
		// líneas por hora que costaban CPU y disco en cada petición.
		Logger:      logger.Default.LogMode(logger.Warn),
		PrepareStmt: true,
		// Fase 5 Paso 2A (idempotencia POS): habilita la traducción de errores de GORM a errores
		// genéricos (p. ej. gorm.ErrDuplicatedKey ante una violación de UNIQUE INDEX), portable entre
		// el driver de MySQL de producción y el de sqlite usado en tests — sin esto, detectar una
		// colisión de idempotencia de forma confiable requeriría inspeccionar el código de error
		// específico del driver. No cambia el comportamiento de ningún error existente, solo permite
		// identificarlos de forma estándar.
		TranslateError: true,
	})
	if err != nil {
		return fmt.Errorf("error conectando a la base de datos: %w", err)
	}

	DB = db
	return nil
}

func AutoMigrate() error {
	if err := DB.AutoMigrate(
		&models.Module{},
		&models.Permission{},
		&models.Role{},
		&models.SchemaMigration{},
		&models.RolePermission{},
		&models.UserRole{},
		&models.User{},
		&models.Company{},
		&models.CompanyAssignment{},
		&models.Contact{},
		&models.Document{},
		&models.DocumentItem{},
		&models.DocumentConsolidationLog{},
		&models.Payment{},
		&models.PaymentAllocation{},
		&models.FirmConfig{},
		&models.PlanCategory{},
		&models.SubscriptionPlan{},
		&models.PlanTier{},
		&models.TukifacFiscalReceipt{},
		&models.ProductCategory{},
		&models.Product{},
		&models.TaxSettlement{},
		&models.TaxSettlementLine{},
		&models.SupervisorPeriod{},
		&models.SupervisorNotApplicableReview{},
		&models.SupervisorMonthlyControl{},
		&models.SupervisorDeclaration{},
		&models.SupervisorTaxLiquidation{},
		&models.SupervisorPdt601Planilla{},
		&models.SupervisorPdt621Record{},
		&models.SupervisorPreliminarVentasRecord{},
		&models.SupervisorChangeLog{},
		&models.SupervisorObservation{},
		&models.SupervisorAttachment{},
		&models.SupervisorNotification{},
		&models.SupervisorMailboxCaptureSlot{},
		&models.ActivityTemplate{},
		&models.ActivityCodeSequence{},
		&models.ActivityTemplateBackfillLog{},
		&models.FinanceCalendar{},
		&models.AdminCalendarEvent{},
		&models.BookType{},
		&models.Book{},
		&models.BookLoan{},
		&models.BookLoanItem{},
		&models.IncorporationPlan{},
		&models.IncorporationStageDef{},
		&models.IncorporationApplicant{},
		&models.Notary{},
		&models.IncorporationFile{},
		&models.IncorporationFileStage{},
		&models.IncorporationAudit{},
		&models.IncorporationPayment{},
		&models.IncorporationCharge{},
		&models.IncorporationExpense{},
		&models.IncorporationRefund{},
		&models.IncorporationPriceTier{},
		&models.IncorporationPartner{},
		&models.IncorporationChecklistItem{},
		&models.IncorporationFileCheck{},
		&models.IncorporationAttachment{},
		&models.IncorporationTemplate{},
		&models.IncorporationTemplateVersion{},
		&models.IncorporationGeneratedDoc{},
		&models.IncorporationSunarpQuery{},
		&models.IncorporationCertPackage{},
		&models.IncorporationCertificate{},
		&models.IncorporationPause{},
		&models.IncorporationSetting{}, &models.IncorporationCatalogPrice{},
		&models.FinanceCalendarMark{},
		&models.FinanceCalendarActivity{},
		&models.ActivityRule{},
		&models.ActivityRuleAudit{},
		&models.ActivityParam{},
		&models.ActivityParamAudit{},
		&models.CompanyAccessCredential{},
		&models.CompanyAccessLog{},
		&models.SunatBuzonMessage{},
		&models.SunatBuzonDayLog{},
		&models.SunatBuzonSync{},
		&models.SireDownload{},
		&models.SireCpeFile{},
		&models.RheHistory{},
		&models.ItfHistory{},
		&models.RheSolHistory{},
		&models.RheSolFile{},
		&models.NpdHistory{},
		&models.DamHistory{},
		&models.DetraccionDownload{},
		&models.DetraccionConstancia{},
		&models.ExchangeRate{},
		&models.AuthEvent{},
		&models.UserSession{},
		&models.SecuritySetting{},
		&models.UserDevice{},
		&models.LoginChallenge{},
		&models.UserTOTP{},
		&models.SunatDueDateCalendarRow{},
		&models.SunatOfficialDueDateRow{},
		&models.FiscalDocumentSeries{},
		&models.EInvoiceSettings{},
		&models.FiscalReceiptLine{},
		&models.FiscalReceiptPayment{},
	); err != nil {
		return err
	}
	// Tablas client_* de la app de clientes (módulo clientapi; no dependen de models).
	return DB.AutoMigrate(clientstore.Models()...)
}
