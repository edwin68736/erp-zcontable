package kernel

import (
	"gorm.io/gorm"

	"log"
	"math"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// Convenciones de respuesta propias y estables: éxito {"data": …}; listas {"data":[…],"pagination":{…}};
// error {"code":"…","message":"…"}.

// OK responde 200 con {"data": data}.
func OK(c fiber.Ctx, data any) error {
	return c.JSON(fiber.Map{"data": data})
}

// Created responde 201 con {"data": data}.
func Created(c fiber.Ctx, data any) error {
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": data})
}

// Fail responde un error con la forma estándar.
func Fail(c fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(fiber.Map{"code": code, "message": message})
}

// BadRequest 400.
func BadRequest(c fiber.Ctx, code, message string) error {
	return Fail(c, fiber.StatusBadRequest, code, message)
}

// NotFound 404 genérico: no revela si el recurso existe en otra empresa.
func NotFound(c fiber.Ctx) error {
	return Fail(c, fiber.StatusNotFound, "not_found", "No se encontró lo que busca.")
}

// ServerError registra el error (sin datos del cliente) y responde 500 genérico.
func ServerError(c fiber.Ctx, err error) error {
	log.Printf("clientapi: %s %s: %v", c.Method(), c.Path(), err)
	return Fail(c, fiber.StatusInternalServerError, "internal_error", "No pudimos completar la operación. Inténtelo de nuevo.")
}

// Pagination metadatos de una lista.
type Pagination struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

const (
	defaultPerPage = 20
	maxPerPage     = 50
)

// ParsePage lee page (≥ 1) y per_page (por defecto 20, máx. 50). La paginación siempre es en servidor.
func ParsePage(c fiber.Ctx) (page, perPage int) {
	page, perPage = 1, defaultPerPage
	if n, err := strconv.Atoi(c.Query("page")); err == nil && n >= 1 {
		page = n
	}
	if n, err := strconv.Atoi(c.Query("per_page")); err == nil && n >= 1 {
		perPage = n
	}
	if perPage > maxPerPage {
		perPage = maxPerPage
	}
	return page, perPage
}

// NewPagination arma los metadatos.
func NewPagination(page, perPage, total int) Pagination {
	tp := 0
	if perPage > 0 {
		tp = int(math.Ceil(float64(total) / float64(perPage)))
	}
	return Pagination{Page: page, PerPage: perPage, Total: total, TotalPages: tp}
}

// List responde 200 con {"data":[…],"pagination":{…}}.
func List(c fiber.Ctx, data any, p Pagination) error {
	return c.JSON(fiber.Map{"data": data, "pagination": p})
}

// Take lee la primera fila de la consulta SIN producir gorm.ErrRecordNotFound: el logger por defecto de GORM imprime ese
// error cada vez, y aquí «no existe» es un resultado normal (usuario inexistente, empresa ajena…). found=false si no hay fila.
func Take(q *gorm.DB, dest any) (found bool, err error) {
	res := q.Limit(1).Find(dest)
	return res.RowsAffected > 0, res.Error
}

// SendPDF entrega un PDF como descarga: nunca se guarda en caché (es información confidencial del cliente) y el navegador no
// intenta adivinar el tipo. filename se limpia a letras, números, punto, guion y guion bajo.
func SendPDF(c fiber.Ctx, filename string, data []byte) error {
	var b strings.Builder
	for _, r := range filename {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	name := b.String()
	if name == "" {
		name = "documento.pdf"
	}
	c.Set(fiber.HeaderContentType, "application/pdf")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="`+name+`"`)
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(data)
}
