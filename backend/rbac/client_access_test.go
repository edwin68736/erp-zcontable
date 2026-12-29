package rbac

import "testing"

// El permiso único de gestión de accesos de clientes: existe, es del área Estudio (configuración del estudio) y solo lo
// llevan el Super usuario y el Administrador del estudio.
func TestClientAccessManage_esDelAreaEstudio(t *testing.T) {
	d, ok := LookupPerm(ClientAccessManage)
	if !ok {
		t.Fatal("estudio.client_access.manage no está en el catálogo")
	}
	if ClientAccessManage != "estudio.client_access.manage" {
		t.Errorf("código inesperado: %s", ClientAccessManage)
	}
	if d.Module != ModEstudio || d.Area() != AreaEstudio || AreaOf(ClientAccessManage) != AreaEstudio {
		t.Errorf("debe ser del módulo y área Estudio (módulo %q, área %q)", d.Module, d.Area())
	}
	has := func(role string) bool {
		for _, c := range RolePermissionCodes(role) {
			if c == ClientAccessManage {
				return true
			}
		}
		return false
	}
	want := map[string]bool{RoleSuperusuario: true, RoleEstudioAdministrador: true}
	for _, r := range SystemRoleCodes() {
		if has(r) != want[r] {
			t.Errorf("rol %s: %s = %v, esperado %v", r, ClientAccessManage, has(r), want[r])
		}
	}
	// Un rol de Estudio puede llevarlo (p. ej. uno propio creado desde Roles y permisos); uno de otra área no.
	if !CanRoleHold(AreaEstudio, ClientAccessManage) || CanRoleHold(AreaContabilidad, ClientAccessManage) || CanRoleHold(AreaAdministracion, ClientAccessManage) {
		t.Error("solo los roles del área Estudio pueden llevar el permiso de accesos de clientes")
	}
}
