package controllers

import (
	"errors"
	"io"

	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// Constitución de empresas, fase 3: socios, checklist, carpeta de adjuntos, plantillas Word y seguimiento de SUNARP.
// Ver y descargar: view. Registrar, subir y generar: manage. Subir plantillas: catalog. Los archivos NO se publican por /storage:
// se descargan solo por estos endpoints, con sesión y permiso.

func (ctrl *IncorporationController) docsOp(c fiber.Ctx, op func(id, uid uint) error) error {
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
	d, err := ctrl.svc.GetDocs(id)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) DocsAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	d, err := ctrl.svc.GetDocs(id)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) SavePartnerAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationPartnerInput](c)
	if err != nil {
		return err
	}
	var pid uint
	if c.Params("pid") != "" {
		if pid, err = incSub(c, "pid"); err != nil {
			return err
		}
	}
	return ctrl.docsOp(c, func(id, uid uint) error { return ctrl.svc.SavePartner(id, pid, b, uid) })
}

func (ctrl *IncorporationController) RemovePartnerAPI(c fiber.Ctx) error {
	pid, err := incSub(c, "pid")
	if err != nil {
		return err
	}
	return ctrl.docsOp(c, func(id, uid uint) error { return ctrl.svc.RemovePartner(id, pid, uid) })
}

type incCheckBody struct {
	Checked bool   `json:"checked"`
	Note    string `json:"note"`
}

func (ctrl *IncorporationController) SetCheckAPI(c fiber.Ctx) error {
	b, err := bodyOf[incCheckBody](c)
	if err != nil {
		return err
	}
	key := c.Params("key")
	return ctrl.docsOp(c, func(id, uid uint) error { return ctrl.svc.SetCheck(id, key, b.Checked, b.Note, uid) })
}

// formBytes lee el archivo del formulario con un tope de tamaño.
func formBytes(c fiber.Ctx, field string, max int64) (string, []byte, error) {
	fh, err := c.FormFile(field)
	if err != nil || fh == nil {
		return "", nil, errors.New("Elija un archivo")
	}
	if fh.Size <= 0 || fh.Size > max {
		return "", nil, errors.New("El archivo está vacío o es demasiado pesado")
	}
	f, err := fh.Open()
	if err != nil {
		return "", nil, errors.New("No se pudo leer el archivo")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(data)) > max {
		return "", nil, errors.New("No se pudo leer el archivo")
	}
	return fh.Filename, data, nil
}

func (ctrl *IncorporationController) AddAttachmentAPI(c fiber.Ctx) error {
	name, data, err := formBytes(c, "file", services.IncorporationMaxAttachment)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	kind := c.FormValue("kind")
	return ctrl.docsOp(c, func(id, uid uint) error { return ctrl.svc.AddAttachment(id, kind, name, data, uid) })
}

func (ctrl *IncorporationController) VoidAttachmentAPI(c fiber.Ctx) error {
	b, err := bodyOf[incVoidBody](c)
	if err != nil {
		return err
	}
	aid, err := incSub(c, "aid")
	if err != nil {
		return err
	}
	return ctrl.docsOp(c, func(id, uid uint) error { return ctrl.svc.VoidAttachment(id, aid, b.Reason, uid) })
}

func sendDownload(c fiber.Ctx, path, name string) error {
	c.Attachment(name)
	return c.SendFile(path)
}

func (ctrl *IncorporationController) DownloadAttachmentAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	aid, err := incSub(c, "aid")
	if err != nil {
		return err
	}
	path, name, err := ctrl.svc.AttachmentFile(id, aid)
	if err != nil {
		return incFail(c, err)
	}
	return sendDownload(c, path, name)
}

type incGenerateBody struct {
	DocKey string `json:"doc_key"`
	Force  bool   `json:"force"`
}

// GenerateDocAPI llena la plantilla; si faltan datos responde 422 con la lista (el usuario puede reintentar con force).
func (ctrl *IncorporationController) GenerateDocAPI(c fiber.Ctx) error {
	b, err := bodyOf[incGenerateBody](c)
	if err != nil {
		return err
	}
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	g, err := ctrl.svc.GenerateDocument(id, b.DocKey, b.Force, uid)
	var pr *services.IncorporationDocProblems
	if errors.As(err, &pr) {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": pr.Error(), "code": "DOC_PROBLEMS", "problems": pr.Problems})
	}
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"id": g.ID}})
}

func (ctrl *IncorporationController) DownloadGeneratedAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	gid, err := incSub(c, "gid")
	if err != nil {
		return err
	}
	if c.Query("format") == "pdf" {
		path, name, err := ctrl.svc.GeneratedPDF(id, gid)
		if err != nil {
			return incFail(c, err)
		}
		return sendDownload(c, path, name)
	}
	path, name, err := ctrl.svc.GeneratedFile(id, gid)
	if err != nil {
		return incFail(c, err)
	}
	return sendDownload(c, path, name)
}

func (ctrl *IncorporationController) TemplatesAPI(c fiber.Ctx) error {
	d, err := ctrl.svc.ListTemplates()
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) UploadTemplateAPI(c fiber.Ctx) error {
	name, data, err := formBytes(c, "file", services.IncorporationMaxTemplate)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	warnings, err := ctrl.svc.UploadTemplate(c.FormValue("doc_key"), c.FormValue("society_type"), c.FormValue("notes"), name, data, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"warnings": warnings}})
}

func (ctrl *IncorporationController) DownloadTemplateAPI(c fiber.Ctx) error {
	vid, err := incSub(c, "vid")
	if err != nil {
		return err
	}
	path, name, err := ctrl.svc.TemplateVersionFile(vid)
	if err != nil {
		return incFail(c, err)
	}
	return sendDownload(c, path, name)
}

func (ctrl *IncorporationController) SampleTemplateAPI(c fiber.Ctx) error {
	data, name, err := ctrl.svc.SampleTemplate(c.Params("key"))
	if err != nil {
		return incFail(c, err)
	}
	c.Attachment(name)
	c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	return c.Send(data)
}

func (ctrl *IncorporationController) SunarpAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	d, err := ctrl.svc.GetSunarp(id)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) AddSunarpQueryAPI(c fiber.Ctx) error {
	b, err := bodyOf[services.IncorporationSunarpInput](c)
	if err != nil {
		return err
	}
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	if err := ctrl.svc.AddSunarpQuery(id, b, uid); err != nil {
		return incFail(c, err)
	}
	d, err := ctrl.svc.GetSunarp(id)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) SunarpPendingAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	r, err := ctrl.svc.SunarpPending(services.IncorporationSunarpPendingParams{Q: c.Query("q"), OnlyToday: c.Query("only_today") == "1", Page: page, PerPage: perPage})
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(r)
}
