package controllers

import (
	"strconv"
	"strings"

	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// BookController área Administración → Archivos contables: libros de las empresas, entregas y devoluciones.
type BookController struct {
	svc *services.BookService
}

func NewBookController() *BookController {
	return &BookController{svc: services.NewBookService()}
}

func bookFail(c fiber.Ctx, err error) error {
	status := fiber.StatusBadRequest
	if strings.Contains(err.Error(), "no encontrad") || strings.Contains(err.Error(), "no hay ningún libro") {
		status = fiber.StatusNotFound
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}

func bookIDParam(c fiber.Ctx) (uint, error) {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "ID inválido")
	}
	return uint(id), nil
}

func queryUint(c fiber.Ctx, key string) uint {
	v, _ := strconv.ParseUint(strings.TrimSpace(c.Query(key, "")), 10, 64)
	return uint(v)
}

func pageParams(c fiber.Ctx) (int, int) {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage, _ := strconv.Atoi(c.Query("per_page", "20"))
	return page, perPage
}

// ─────────────── Tipos y empresas ───────────────

func (ctrl *BookController) ListTypesAPI(c fiber.Ctx) error {
	rows, err := ctrl.svc.ListTypes(c.Query("active", "") == "1")
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *BookController) CreateTypeAPI(c fiber.Ctx) error {
	var body services.BookTypeInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	t, err := ctrl.svc.CreateType(body)
	if err != nil {
		return bookFail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": t})
}

func (ctrl *BookController) UpdateTypeAPI(c fiber.Ctx) error {
	id, err := bookIDParam(c)
	if err != nil {
		return err
	}
	var body services.BookTypeInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	t, err := ctrl.svc.UpdateType(id, body)
	if err != nil {
		return bookFail(c, err)
	}
	return c.JSON(fiber.Map{"data": t})
}

func (ctrl *BookController) CompaniesAPI(c fiber.Ctx) error {
	rows, err := ctrl.svc.Companies()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *BookController) FirmAPI(c fiber.Ctx) error {
	f, err := ctrl.svc.Firm()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": f})
}

// ─────────────── Libros ───────────────

func (ctrl *BookController) ListBooksAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	out, err := ctrl.svc.ListBooks(services.BookListParams{
		Q: c.Query("q", ""), CompanyID: queryUint(c, "company_id"), TypeID: queryUint(c, "type_id"),
		Status: c.Query("status", ""), Today: c.Query("today", ""), Page: page, PerPage: perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{
		"data": out.Rows, "total": out.Total, "page": out.Page, "per_page": out.PerPage,
		"total_pages": out.TotalPages, "counts": out.Counts,
	})
}

// InCustodyAPI libros de una empresa que están en el estudio (los que se pueden entregar).
func (ctrl *BookController) InCustodyAPI(c fiber.Ctx) error {
	rows, err := ctrl.svc.BooksInCustody(queryUint(c, "company_id"))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *BookController) GetBookAPI(c fiber.Ctx) error {
	id, err := bookIDParam(c)
	if err != nil {
		return err
	}
	b, err := ctrl.svc.GetBook(id)
	if err != nil {
		return bookFail(c, err)
	}
	return c.JSON(fiber.Map{"data": b})
}

func (ctrl *BookController) GetByCodeAPI(c fiber.Ctx) error {
	b, err := ctrl.svc.GetBookByCode(c.Params("code"))
	if err != nil {
		return bookFail(c, err)
	}
	return c.JSON(fiber.Map{"data": b})
}

func (ctrl *BookController) CreateBookAPI(c fiber.Ctx) error {
	var body services.BookInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, _ := getUserID(c)
	b, err := ctrl.svc.CreateBook(body, uid)
	if err != nil {
		return bookFail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": b})
}

func (ctrl *BookController) UpdateBookAPI(c fiber.Ctx) error {
	id, err := bookIDParam(c)
	if err != nil {
		return err
	}
	var body services.BookInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	b, err := ctrl.svc.UpdateBook(id, body)
	if err != nil {
		return bookFail(c, err)
	}
	return c.JSON(fiber.Map{"data": b})
}

func (ctrl *BookController) BookStatusAPI(c fiber.Ctx) error {
	id, err := bookIDParam(c)
	if err != nil {
		return err
	}
	var body struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	b, err := ctrl.svc.SetBookStatus(id, body.Action, body.Note)
	if err != nil {
		return bookFail(c, err)
	}
	return c.JSON(fiber.Map{"data": b})
}

// ─────────────── Entregas ───────────────

func (ctrl *BookController) ListLoansAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	out, err := ctrl.svc.ListLoans(services.LoanListParams{
		Q: c.Query("q", ""), CompanyID: queryUint(c, "company_id"), Status: c.Query("status", ""),
		Today: c.Query("today", ""), Page: page, PerPage: perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{
		"data": out.Rows, "total": out.Total, "page": out.Page, "per_page": out.PerPage,
		"total_pages": out.TotalPages, "counts": out.Counts,
	})
}

func (ctrl *BookController) GetLoanAPI(c fiber.Ctx) error {
	id, err := bookIDParam(c)
	if err != nil {
		return err
	}
	l, err := ctrl.svc.GetLoan(id)
	if err != nil {
		return bookFail(c, err)
	}
	return c.JSON(fiber.Map{"data": l})
}

func (ctrl *BookController) CreateLoanAPI(c fiber.Ctx) error {
	var body services.LoanInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, _ := getUserID(c)
	l, err := ctrl.svc.CreateLoan(body, uid)
	if err != nil {
		return bookFail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": l})
}

func (ctrl *BookController) ReturnLoanAPI(c fiber.Ctx) error {
	id, err := bookIDParam(c)
	if err != nil {
		return err
	}
	var body struct {
		Items []services.ReturnItemInput `json:"items"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, _ := getUserID(c)
	out, err := ctrl.svc.ReturnItems(id, body.Items, uid)
	if err != nil {
		return bookFail(c, err)
	}
	return c.JSON(fiber.Map{"data": out})
}

func (ctrl *BookController) VoidLoanAPI(c fiber.Ctx) error {
	id, err := bookIDParam(c)
	if err != nil {
		return err
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, _ := getUserID(c)
	l, err := ctrl.svc.VoidLoan(id, body.Reason, uid)
	if err != nil {
		return bookFail(c, err)
	}
	return c.JSON(fiber.Map{"data": l})
}
