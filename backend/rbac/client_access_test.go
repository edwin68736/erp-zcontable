package rbac

import "testing"

// El permiso único de gestión de accesos de clientes: existe, lo tienen Super usuario y Administrador y ningún otro rol.
func TestClientAccessManage_soloSuperusuarioYAdministrador(t *testing.T) {
	if _, ok := LookupPerm(ClientAccessManage); !ok {
		t.Fatal("client_access.manage no está en el catálogo")
	}
	has := func(role string) bool {
		for _, c := range RolePermissionCodes(role) {
			if c == ClientAccessManage {
				return true
			}
		}
		return false
	}
	want := map[string]bool{RoleSuperusuario: true, RoleAdministrador: true}
	for _, r := range SystemRoleCodes() {
		if has(r) != want[r] {
			t.Errorf("rol %s: client_access.manage = %v, esperado %v", r, has(r), want[r])
		}
	}
}
