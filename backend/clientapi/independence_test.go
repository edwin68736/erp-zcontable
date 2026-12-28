package clientapi

// Prueba guardiana de independencia (diseño §3.3 y §8): la API del cliente no puede depender de Contabilidad ni de
// Administración, y las pantallas no pueden conocerse entre sí. Revisa el código de producción (no los _test.go).

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modPrefix = "miappfiber/"

// forbidden paquetes del ERP que ningún paquete de clientapi/** puede importar.
var forbidden = []string{"controllers", "services", "middleware", "routes", "rbac", "authclaims", "models", "database"}

// shared los únicos paquetes que pueden usar los demás.
var shared = map[string]bool{"kernel": true, "rules": true, "store": true}

type pkgInfo struct {
	imports map[string][]string // import → archivos
	files   int
}

func scan(t *testing.T) map[string]*pkgInfo {
	t.Helper()
	pkgs := map[string]*pkgInfo{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		dir := filepath.ToSlash(filepath.Dir(path)) // "." para la raíz
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		p := pkgs[dir]
		if p == nil {
			p = &pkgInfo{imports: map[string][]string{}}
			pkgs[dir] = p
		}
		p.files++
		for _, im := range f.Imports {
			ip, _ := strconv.Unquote(im.Path.Value)
			p.imports[ip] = append(p.imports[ip], path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return pkgs
}

func TestIndependencia_ningunPaqueteImportaElERP(t *testing.T) {
	pkgs := scan(t)
	if len(pkgs) < 10 {
		t.Fatalf("la prueba solo vio %d paquetes: ¿se movió el módulo?", len(pkgs))
	}
	for dir, p := range pkgs {
		for imp, files := range p.imports {
			for _, bad := range forbidden {
				if imp == modPrefix+bad || strings.HasPrefix(imp, modPrefix+bad+"/") {
					t.Errorf("clientapi/%s importa %q (prohibido) en %v", dir, imp, files)
				}
			}
		}
	}
}

func TestIndependencia_lasPantallasNoSeConocenEntreSi(t *testing.T) {
	pkgs := scan(t)
	const own = modPrefix + "clientapi/"
	var leaves []string
	for dir := range pkgs {
		if dir != "." && !shared[dir] {
			leaves = append(leaves, dir)
		}
	}
	sort.Strings(leaves)
	for _, want := range []string{"auth", "home", "statement", "settlements", "payinfo", "duedates", "compliance", "notifications", "team", "settings", "access"} {
		if _, ok := pkgs[want]; !ok {
			t.Errorf("falta el paquete clientapi/%s", want)
		}
	}
	for _, dir := range leaves {
		for imp, files := range pkgs[dir].imports {
			if !strings.HasPrefix(imp, own) {
				continue
			}
			target := strings.TrimPrefix(imp, own)
			if !shared[target] {
				t.Errorf("clientapi/%s importa clientapi/%s (solo se permite kernel, rules y store) en %v", dir, target, files)
			}
		}
	}
}

func TestIndependencia_capasCompartidasSinDependenciasHaciaArriba(t *testing.T) {
	pkgs := scan(t)
	const own = modPrefix + "clientapi/"
	allowed := map[string]map[string]bool{
		"rules":  {},
		"store":  {},
		"kernel": {"store": true},
	}
	for dir, ok := range allowed {
		for imp, files := range pkgs[dir].imports {
			if strings.HasPrefix(imp, modPrefix) && !ok[strings.TrimPrefix(imp, own)] {
				t.Errorf("clientapi/%s importa %q (debe ser autocontenido) en %v", dir, imp, files)
			}
		}
	}
}

// Todo literal que parezca una ruta /api/… debe estar bajo /api/client/v1 (las rutas del personal se registran en
// routes.go con rutas relativas, no aquí).
func TestIndependencia_rutasSoloBajoApiClientV1(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, _ := strconv.Unquote(lit.Value)
			if strings.HasPrefix(s, "/api/") && s != "/api/client/v1" && !strings.HasPrefix(s, "/api/client/v1/") {
				t.Errorf("%s: la ruta %q está fuera de /api/client/v1", path, s)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
