package middleware

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"miappfiber/database"
	"miappfiber/models"
	"miappfiber/rbac"
	"miappfiber/services"

	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

// Cada área tiene sus propios permisos: tener «vender» en Contabilidad no sirve para vender en Administración.

func areaTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&models.Module{}, &models.Permission{}, &models.Role{}, &models.RolePermission{},
		&models.UserRole{}, &models.User{}, &models.SchemaMigration{}, &models.Product{}); err != nil {
		t.Fatal(err)
	}
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev })
	if err := database.SeedRBAC(db); err != nil {
		t.Fatal(err)
	}
	services.Authz().InvalidateAll()
	return db
}

// userWith crea un usuario con un rol propio que tiene exactamente esos permisos.
func userWith(t *testing.T, db *gorm.DB, name string, codes ...string) uint {
	t.Helper()
	role := models.Role{Code: "r_" + name, Name: name}
	db.Create(&role)
	for _, c := range codes {
		var p models.Permission
		if err := db.Where("code = ?", c).First(&p).Error; err != nil {
			t.Fatalf("permiso %s: %v", c, err)
		}
		db.Create(&models.RolePermission{RoleID: role.ID, PermissionID: p.ID})
	}
	u := models.User{Name: name, Username: name, Active: true}
	db.Create(&u)
	db.Create(&models.UserRole{UserID: u.ID, RoleID: role.ID})
	services.Authz().InvalidateAll()
	return u.ID
}

func areaApp(uid uint) *fiber.App {
	app := fiber.New()
	app.Use(func(c fiber.Ctx) error { c.Locals("user_id", uid); return c.Next() })
	ok := func(c fiber.Ctx) error { return c.SendString("ok:" + ScopedArea(c)) }
	emit := AreaPermissions{"contabilidad": {rbac.SalesEmit}, "administracion": {rbac.AdminSalesEmit}}
	upd := AreaPermissions{"contabilidad": {rbac.ProductsUpdate}, "administracion": {rbac.AdminProductsUpdate}}
	view := AreaPermissions{"contabilidad": {rbac.ProductsView}, "administracion": {rbac.AdminProductsView}}
	app.Post("/sales", RequireAreaPermission(AreaBody("administracion"), emit), ok)
	app.Get("/sales", RequireAreaPermission(AreaQuery("administracion"), emit), ok)
	app.Get("/series", RequireAreaPermission(AreaQuery(""), emit), ok)
	app.Put("/products/:id", RequireAreaPermission(AreaOfRow(&models.Product{}), upd), ok)
	app.Post("/copy", RequireProductCopyPermission(view, upd), ok)
	return app
}

func call(t *testing.T, app *fiber.App, method, url, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 100)
	n, _ := resp.Body.Read(buf)
	return resp.StatusCode, string(buf[:n])
}

func TestAreaPermission_vender_enUnaAreaNoValeEnLaOtra(t *testing.T) {
	db := areaTestDB(t)
	conta := userWith(t, db, "conta", rbac.SalesEmit)
	adm := userWith(t, db, "adm", rbac.AdminSalesEmit)
	ambas := userWith(t, db, "ambas", rbac.SalesEmit, rbac.AdminSalesEmit)

	cases := []struct {
		name   string
		uid    uint
		method string
		url    string
		body   string
		want   int
	}{
		{"conta vende en contabilidad", conta, "POST", "/sales", `{"area":"contabilidad"}`, 200},
		{"conta NO vende en administración", conta, "POST", "/sales", `{"area":"administracion"}`, 403},
		{"sin área en el cuerpo es administración: conta no puede", conta, "POST", "/sales", `{}`, 403},
		{"adm vende en administración", adm, "POST", "/sales", `{"area":"administracion"}`, 200},
		{"adm sin área en el cuerpo (por defecto administración)", adm, "POST", "/sales", `{}`, 200},
		{"adm NO vende en contabilidad", adm, "POST", "/sales", `{"area":"contabilidad"}`, 403},
		{"un área inventada cuenta como contabilidad", adm, "POST", "/sales", `{"area":"otra"}`, 403},
		{"ambas venden en las dos", ambas, "POST", "/sales", `{"area":"contabilidad"}`, 200},
		{"historial de contabilidad lo ve quien tiene el permiso", conta, "GET", "/sales?area=contabilidad", "", 200},
		{"historial de administración, no", conta, "GET", "/sales?area=administracion", "", 403},
		{"historial sin área = administración", conta, "GET", "/sales", "", 403},
	}
	for _, c := range cases {
		app := areaApp(c.uid)
		if got, body := call(t, app, c.method, c.url, c.body); got != c.want {
			t.Errorf("%s: %d (%s), esperaba %d", c.name, got, body, c.want)
		}
	}
}

func TestAreaPermission_sinAreaSeAcotaALoQuePuede(t *testing.T) {
	db := areaTestDB(t)
	conta := userWith(t, db, "conta", rbac.SalesEmit)
	adm := userWith(t, db, "adm", rbac.AdminSalesEmit)
	ambas := userWith(t, db, "ambas", rbac.SalesEmit, rbac.AdminSalesEmit)
	nadie := userWith(t, db, "nadie", rbac.SalesHistory)

	for _, c := range []struct {
		uid  uint
		want int
		body string
	}{{conta, 200, "ok:contabilidad"}, {adm, 200, "ok:administracion"}, {ambas, 200, "ok:"}, {nadie, 403, ""}} {
		got, body := call(t, areaApp(c.uid), "GET", "/series", "")
		if got != c.want || (c.want == 200 && body != c.body) {
			t.Errorf("usuario %d: %d %q, esperaba %d %q", c.uid, got, body, c.want, c.body)
		}
	}
}

func TestAreaPermission_registroSeAutorizaPorSuArea(t *testing.T) {
	db := areaTestDB(t)
	nA, nC := "Servicio admin", "Servicio conta"
	pAdm := models.Product{Name: &nA, Area: "administracion", Active: true}
	pCon := models.Product{Name: &nC, Area: "contabilidad", Active: true}
	db.Create(&pAdm)
	db.Create(&pCon)
	conta := userWith(t, db, "conta", rbac.ProductsUpdate)
	adm := userWith(t, db, "adm", rbac.AdminProductsUpdate)

	url := func(p models.Product) string { return "/products/" + itoa(p.ID) }
	if got, _ := call(t, areaApp(conta), "PUT", url(pAdm), `{}`); got != 403 {
		t.Errorf("editar producto de Administración con el permiso de Contabilidad: %d, esperaba 403", got)
	}
	if got, _ := call(t, areaApp(conta), "PUT", url(pCon), `{}`); got != 200 {
		t.Errorf("editar producto de Contabilidad con su permiso: %d, esperaba 200", got)
	}
	if got, _ := call(t, areaApp(adm), "PUT", url(pAdm), `{}`); got != 200 {
		t.Errorf("editar producto de Administración con su permiso: %d, esperaba 200", got)
	}
	if got, _ := call(t, areaApp(adm), "PUT", url(pCon), `{}`); got != 403 {
		t.Errorf("editar producto de Contabilidad con el permiso de Administración: %d, esperaba 403", got)
	}
}

func TestAreaPermission_copiarExigeVerOrigenYCrearDestino(t *testing.T) {
	db := areaTestDB(t)
	ok := userWith(t, db, "ok", rbac.ProductsView, rbac.AdminProductsUpdate)
	soloDestino := userWith(t, db, "destino", rbac.AdminProductsUpdate)
	if got, _ := call(t, areaApp(ok), "POST", "/copy", `{"from":"contabilidad","to":"administracion"}`); got != 200 {
		t.Errorf("copiar con permisos de origen y destino: %d", got)
	}
	if got, _ := call(t, areaApp(soloDestino), "POST", "/copy", `{"from":"contabilidad","to":"administracion"}`); got != 403 {
		t.Errorf("copiar sin ver el catálogo de origen: %d, esperaba 403", got)
	}
}

func itoa(n uint) string { return strconv.FormatUint(uint64(n), 10) }
