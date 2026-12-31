package controllers

import (
	"strconv"

	"miappfiber/rbac"
	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// Dinero de Constitución de empresas (fase 2): cobros, cargos, egresos, devoluciones, cotizador y cobranzas.
// Ver y registrar: permisos view/manage. Anular cobros y cargos y resolver devoluciones: supervise. Márgenes: finance.

func incSub(c fiber.Ctx, name string) (uint, error) {
	n, err := strconv.ParseUint(c.Params(name), 10, 64)
	if err != nil || n == 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "ID inválido")
	}
	return uint(n), nil
}

func (ctrl *IncorporationController) CatalogsAPI(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"data": ctrl.svc.MoneyCatalogs(c.Query("plan", ""))})
}

func (ctrl *IncorporationController) QuoteAPI(c fiber.Ctx) error {
	capital, err := strconv.ParseFloat(c.Query("capital", ""), 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "El monto de capital debe ser un número mayor que cero"})
	}
	partners, _ := strconv.Atoi(c.Query("partners", "0"))
	q, err := ctrl.svc.Quote(c.Query("plan", ""), capital, partners, c.Query("clauses", "") == "1")
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": q}) // null si el capital no entra en el tarifario
}

func (ctrl *IncorporationController) MoneyAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	d, err := ctrl.svc.GetMoney(id, services.Authz().HasPermission(uid, rbac.IncorporationFinance))
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

// moneyOp ejecuta una operación de dinero y devuelve el detalle actualizado.
func (ctrl *IncorporationController) moneyOp(c fiber.Ctx, needSupervise bool, op func(id, uid uint) error) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	if needSupervise && !services.Authz().HasPermission(uid, rbac.IncorporationSupervise) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Esta acción es de la supervisión"})
	}
	if err := op(id, uid); err != nil {
		return incFail(c, err)
	}
	d, err := ctrl.svc.GetMoney(id, services.Authz().HasPermission(uid, rbac.IncorporationFinance))
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func bodyOf[T any](c fiber.Ctx) (T, error) {
	var b T
	if err := c.Bind().Body(&b); err != nil {
		return b, fiber.NewError(fiber.StatusBadRequest, "Datos inválidos")
	}
	return b, nil
}

func (ctrl *IncorporationController) AddPaymentAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationPaymentInput](c)
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, false, func(id, uid uint) error { return ctrl.svc.AddPayment(id, b, uid) })
}

type incVoidBody struct {
	Reason string `json:"reason"`
}

func (ctrl *IncorporationController) VoidPaymentAPI(c fiber.Ctx) error {
	b, err := bodyOf[incVoidBody](c)
	if err != nil {
		return err
	}
	sub, err := incSub(c, "pid")
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, true, func(id, uid uint) error { return ctrl.svc.VoidPayment(id, sub, b.Reason, uid) })
}

func (ctrl *IncorporationController) AddChargeAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationChargeInput](c)
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, false, func(id, uid uint) error { return ctrl.svc.AddCharge(id, b, uid) })
}

func (ctrl *IncorporationController) VoidChargeAPI(c fiber.Ctx) error {
	b, err := bodyOf[incVoidBody](c)
	if err != nil {
		return err
	}
	sub, err := incSub(c, "cid")
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, true, func(id, uid uint) error { return ctrl.svc.VoidCharge(id, sub, b.Reason, uid) })
}

func (ctrl *IncorporationController) AddExpenseAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationExpenseInput](c)
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, false, func(id, uid uint) error { return ctrl.svc.AddExpense(id, b, uid) })
}

func (ctrl *IncorporationController) VoidExpenseAPI(c fiber.Ctx) error {
	b, err := bodyOf[incVoidBody](c)
	if err != nil {
		return err
	}
	sub, err := incSub(c, "eid")
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, false, func(id, uid uint) error { return ctrl.svc.VoidExpense(id, sub, b.Reason, uid) })
}

func (ctrl *IncorporationController) PreloadExpensesAPI(c fiber.Ctx) error {
	return ctrl.moneyOp(c, false, func(id, uid uint) error { _, err := ctrl.svc.PreloadExpenses(id, uid); return err })
}

func (ctrl *IncorporationController) ConfirmExpensesAPI(c fiber.Ctx) error {
	return ctrl.moneyOp(c, false, func(id, uid uint) error { return ctrl.svc.ConfirmExpenses(id, uid) })
}

func (ctrl *IncorporationController) RequestRefundAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationRefundInput](c)
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, false, func(id, uid uint) error { return ctrl.svc.RequestRefund(id, b, uid) })
}

type incDecideBody struct {
	Approve bool   `json:"approve"`
	Note    string `json:"note"`
}

func (ctrl *IncorporationController) DecideRefundAPI(c fiber.Ctx) error {
	b, err := bodyOf[incDecideBody](c)
	if err != nil {
		return err
	}
	sub, err := incSub(c, "rid")
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, true, func(id, uid uint) error { return ctrl.svc.DecideRefund(id, sub, b.Approve, b.Note, uid) })
}

func (ctrl *IncorporationController) CollectionsAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	out, err := ctrl.svc.ListCollections(services.IncorporationCollectionsParams{
		PlanCode: c.Query("plan", ""), Q: c.Query("q", ""), ResponsibleID: queryUint(c, "responsible_id"), Page: page, PerPage: perPage,
	})
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(out)
}

// Comprobantes de los cobros (D11): completar el de un cobro y el reporte de lo que falta.

func (ctrl *IncorporationController) SetVoucherAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationVoucherInput](c)
	if err != nil {
		return err
	}
	sub, err := incSub(c, "pid")
	if err != nil {
		return err
	}
	return ctrl.moneyOp(c, false, func(id, uid uint) error { return ctrl.svc.SetPaymentVoucher(id, sub, b, uid) })
}

func (ctrl *IncorporationController) VouchersReportAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	r, err := ctrl.svc.VouchersReport(services.IncorporationVoucherParams{Kind: c.Query("kind", ""), Page: page, PerPage: perPage})
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(r)
}
