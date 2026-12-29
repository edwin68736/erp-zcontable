package controllers

import (
	"miappfiber/config"
	"miappfiber/services"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// BirthdayCardController diseño global de la tarjeta de cumpleaños de los gerentes.
type BirthdayCardController struct {
	svc *services.BirthdayCardService
}

func NewBirthdayCardController() *BirthdayCardController {
	return &BirthdayCardController{svc: services.NewBirthdayCardService()}
}

func (ctrl *BirthdayCardController) GetAPI(c fiber.Ctx) error {
	data, err := ctrl.svc.Get()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

func (ctrl *BirthdayCardController) SaveAPI(c fiber.Ctx) error {
	var body services.BirthdayCardTemplate
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	data, err := ctrl.svc.Save(body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// UploadBackgroundAPI sube la imagen de fondo propia de la tarjeta.
func (ctrl *BirthdayCardController) UploadBackgroundAPI(c fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Archivo inválido"})
	}
	if fh.Size <= 0 || fh.Size > 10*1024*1024 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "La imagen excede el tamaño permitido (10 MB)"})
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp":
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Formato no permitido: use PNG, JPG o WebP"})
	}
	token, err := randomHex(12)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "No se pudo procesar el archivo"})
	}
	fileName := "birthday_bg_" + token + ext
	storagePath := filepath.Join(config.AppConfig.StoragePath, "firm", fileName)
	if err := os.MkdirAll(filepath.Dir(storagePath), 0755); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "No se pudo crear el almacenamiento"})
	}
	if err := c.SaveFile(fh, storagePath); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "No se pudo guardar el archivo"})
	}
	data, err := ctrl.svc.SetBackground("/" + path.Join("storage", "firm", fileName))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}
