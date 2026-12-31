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
	var body services.CardDesign
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	data, err := ctrl.svc.SaveDesign(body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// storeImage guarda la imagen subida en el almacenamiento del estudio y devuelve su ruta pública (o el error con su código).
func (ctrl *BirthdayCardController) storeImage(c fiber.Ctx, prefix string) (string, int, string) {
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return "", fiber.StatusBadRequest, "Archivo inválido"
	}
	if fh.Size <= 0 || fh.Size > 10*1024*1024 {
		return "", fiber.StatusBadRequest, "La imagen excede el tamaño permitido (10 MB)"
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp":
	default:
		return "", fiber.StatusBadRequest, "Formato no permitido: use PNG, JPG o WebP"
	}
	token, err := randomHex(12)
	if err != nil {
		return "", fiber.StatusInternalServerError, "No se pudo procesar el archivo"
	}
	fileName := prefix + token + ext
	storagePath := filepath.Join(config.AppConfig.StoragePath, "firm", fileName)
	if err := os.MkdirAll(filepath.Dir(storagePath), 0755); err != nil {
		return "", fiber.StatusInternalServerError, "No se pudo crear el almacenamiento"
	}
	if err := c.SaveFile(fh, storagePath); err != nil {
		return "", fiber.StatusInternalServerError, "No se pudo guardar el archivo"
	}
	return "/" + path.Join("storage", "firm", fileName), 0, ""
}

// UploadAssetAPI sube una imagen para usarla en el diseño (fondo o elemento) y devuelve su ruta.
func (ctrl *BirthdayCardController) UploadAssetAPI(c fiber.Ctx) error {
	url, status, msg := ctrl.storeImage(c, "birthday_asset_")
	if msg != "" {
		return c.Status(status).JSON(fiber.Map{"error": msg})
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"url": url}})
}

// UploadBackgroundAPI sube la imagen de fondo propia de la tarjeta (diseño antiguo de plantilla fija).
func (ctrl *BirthdayCardController) UploadBackgroundAPI(c fiber.Ctx) error {
	url, status, msg := ctrl.storeImage(c, "birthday_bg_")
	if msg != "" {
		return c.Status(status).JSON(fiber.Map{"error": msg})
	}
	data, err := ctrl.svc.SetBackground(url)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}
