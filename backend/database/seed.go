package database

import (
	"miappfiber/models"
)

func Seed() error {
	// Solo insertar si no hay usuarios
	var count int64
	DB.Model(&models.User{}).Count(&count)
	if count == 0 {
		email := "admin@admin.com"
		admin := models.User{
			Name:     "Admin",
			Username: "admin",
			Email:    &email,
		}
		if err := admin.SetPassword("123456"); err != nil {
			return err
		}
		if err := DB.Create(&admin).Error; err != nil {
			return err
		}
	}

	// Configuración del estudio por defecto
	var cfgCount int64
	DB.Model(&models.FirmConfig{}).Count(&cfgCount)
	if cfgCount == 0 {
		cfg := models.FirmConfig{
			Name:    "Estudio Contable Demo",
			RUC:     "20123456789",
			Address: "Av. Principal 123, Lima",
			Phone:   "+51 123 456 789",
			Email:   "contacto@estudiodemo.com",
		}
		if err := DB.Create(&cfg).Error; err != nil {
			return err
		}
	}

	var pcCount int64
	DB.Model(&models.ProductCategory{}).Count(&pcCount)
	if pcCount == 0 {
		if err := DB.Create(&models.ProductCategory{Name: "Servicios", SortOrder: 0, Active: true}).Error; err != nil {
			return err
		}
		if err := DB.Create(&models.ProductCategory{Name: "Productos", SortOrder: 1, Active: true}).Error; err != nil {
			return err
		}
	}

	if err := SeedAdminProductCategories(); err != nil {
		return err
	}

	if err := SeedFiscalDocumentSeries(); err != nil {
		return err
	}

	if err := SeedActivityRules(DB); err != nil {
		return err
	}

	return nil
}

// SeedAdminProductCategories crea las categorías base del catálogo de Administración (Servicios y
// Productos) si ese catálogo aún no tiene ninguna. Es idempotente: no repone las que se borren a propósito
// una vez que exista al menos una.
func SeedAdminProductCategories() error {
	var n int64
	if err := DB.Model(&models.ProductCategory{}).Where("area = ?", models.ProductAreaAdministracion).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	for i, name := range []string{"Servicios", "Productos"} {
		if err := DB.Create(&models.ProductCategory{Name: name, Area: models.ProductAreaAdministracion, SortOrder: i, Active: true}).Error; err != nil {
			return err
		}
	}
	return nil
}
