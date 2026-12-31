package controllers

import (
	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// Constitución de empresas, fase 4: paquetes de certificados digitales y certificados de cada expediente SAC-S.
// Ver: view. Registrar, corregir y anular certificados: manage. Comprar/editar paquetes: catalog.

func (ctrl *IncorporationController) certOp(c fiber.Ctx, op func(id, uid uint) error) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	if err := op(id, uid); err != nil {
		return incFail(c, err)
	}
	d, err := ctrl.svc.FileCertificates(id)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) FileCertificatesAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	d, err := ctrl.svc.FileCertificates(id)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) SaveCertificateAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationCertInput](c)
	if err != nil {
		return err
	}
	var cid uint
	if c.Params("cid") != "" {
		if cid, err = incSub(c, "cid"); err != nil {
			return err
		}
	}
	return ctrl.certOp(c, func(id, uid uint) error { return ctrl.svc.SaveCertificate(id, cid, b, uid) })
}

func (ctrl *IncorporationController) VoidCertificateAPI(c fiber.Ctx) error {
	b, err := bodyOf[incVoidBody](c)
	if err != nil {
		return err
	}
	cid, err := incSub(c, "cid")
	if err != nil {
		return err
	}
	return ctrl.certOp(c, func(id, uid uint) error { return ctrl.svc.VoidCertificate(id, cid, b.Reason, uid) })
}

func (ctrl *IncorporationController) CertAlertsAPI(c fiber.Ctx) error {
	d, err := ctrl.svc.CertAlerts()
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) CertPackagesAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	r, err := ctrl.svc.ListCertPackages(page, perPage)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(r)
}

func (ctrl *IncorporationController) SaveCertPackageAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationCertPackageInput](c)
	if err != nil {
		return err
	}
	var pid uint
	if c.Params("pid") != "" {
		if pid, err = incSub(c, "pid"); err != nil {
			return err
		}
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	d, err := ctrl.svc.SaveCertPackage(pid, b, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) CertificatesAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	r, err := ctrl.svc.ListCertificates(services.IncorporationCertParams{
		PackageID: queryUint(c, "package_id"), State: c.Query("state"), Q: c.Query("q"), Page: page, PerPage: perPage,
	})
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(r)
}

// CompanyLookupAPI buscador de empresas del módulo (RUC y razón social), para quien no tiene acceso al listado de Contabilidad.
func (ctrl *IncorporationController) CompanyLookupAPI(c fiber.Ctx) error {
	r, err := ctrl.svc.CompanyLookup(c.Query("q"))
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": r})
}
