package architecture_test

import (
	"errors"
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var moduleRoot = filepath.Join("..", "..")

type packageInfo struct {
	localPath string
	imports   []string
}

type forbiddenEdge struct {
	from    string
	to      string
	because string
}

var forbiddenEdges = []forbiddenEdge{
	{"internal/model", "internal/", "el dominio es el núcleo y no depende de ninguna otra capa"},
	{"internal/model", "net/http", "el dominio no conoce el transporte"},

	{"internal/service", "internal/controller", "la orquestación no depende del borde HTTP"},
	{"internal/service", "internal/server", "la orquestación no depende del borde HTTP"},
	{"internal/service", "internal/httphandler", "la orquestación no depende del borde HTTP"},
	{"internal/service", "internal/middleware", "la orquestación no depende del borde HTTP"},
	{"internal/service", "net/http", "el service no sabe de HTTP: traduce errores de dominio, no status codes"},
	{"internal/service", "github.com/prometheus/", "las métricas entran al service por un puerto, nunca por la librería"},

	{"internal/persistence", "internal/service", "la persistencia no mira hacia arriba"},
	{"internal/persistence", "internal/controller", "la persistencia no mira hacia arriba"},
	{"internal/persistence", "internal/server", "la persistencia no mira hacia arriba"},
	{"internal/persistence", "internal/middleware", "la persistencia no mira hacia arriba"},
	{"internal/persistence", "net/http", "la persistencia no conoce el transporte"},

	// internal/controller/dto -> internal/service es un borde permitido: tres
	// factories from_<modelo>() toman tipos de resultado del service
	// (market.go: CancelOrderResponseDesdeModelo, TransactionResponseDesdeModelo,
	// TransactionPageResponseDesdeModelo). Por eso esta regla sólo prohíbe
	// internal/controller -> internal/persistence, no -> internal/service.
	{"internal/controller", "internal/persistence", "el controller llega a los datos por el service"},

	{"internal/adapters", "internal/service", "una integración externa no conoce a quien la orquesta"},
	{"internal/adapters", "internal/persistence", "una integración externa no escribe en la base"},
	{"internal/adapters", "internal/controller", "una integración externa no conoce el borde HTTP"},

	// internal/dto puede importar net/http: PlayerFilterDesdeQuery recibe
	// *http.Request porque el DTO es la forma del borde HTTP. La regla "no
	// conocer HTTP" aplica a model/service/persistence, no a los DTO.
	{"internal/dto", "internal/service", "internal/dto sólo depende del dominio"},
	{"internal/dto", "internal/persistence", "un DTO no toca la persistencia"},
}

var knownLayers = map[string]string{
	"model":         "dominio",
	"dto":           "borde (forma de request/response)",
	"controller":    "borde HTTP",
	"httphandler":   "borde HTTP (infraestructura)",
	"middleware":    "borde HTTP (infraestructura)",
	"server":        "transporte",
	"service":       "orquestación",
	"persistence":   "persistencia",
	"adapters":      "integración con sistemas externos",
	"configuration": "configuración",
	"logger":        "observabilidad",
	"metrics":       "observabilidad",
	"testsupport":   "helpers de test",
	"testutil":      "helpers de test",
}

func readModulePath(t *testing.T) string {
	t.Helper()

	goModPath := filepath.Join(moduleRoot, "go.mod")
	raw, err := os.ReadFile(goModPath) //nolint:gosec // ruta fija del repositorio
	if err != nil {
		t.Fatalf("no se pudo leer go.mod: %v", err)
	}

	for _, line := range strings.Split(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest)
		}
	}

	t.Fatal("go.mod no declara ningún module")
	return ""
}

func localImportForm(importPath, modulePath string) string {
	prefix := modulePath + "/"
	if rest, ok := strings.CutPrefix(importPath, prefix); ok {
		return rest
	}
	return importPath
}

func discoverPackages(t *testing.T) map[string]packageInfo {
	t.Helper()

	modulePath := readModulePath(t)
	packages := map[string]packageInfo{}

	for _, tree := range []string{"internal", "cmd"} {
		root := filepath.Join(moduleRoot, tree)

		err := filepath.WalkDir(root, func(dir string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !entry.IsDir() {
				return nil
			}

			pkg, importErr := build.ImportDir(dir, 0)
			var noGoFiles *build.NoGoError
			if errors.As(importErr, &noGoFiles) {
				return nil
			}
			if importErr != nil {
				return importErr
			}

			localPath, relErr := filepath.Rel(moduleRoot, dir)
			if relErr != nil {
				return relErr
			}
			localPath = filepath.ToSlash(localPath)

			imports := make([]string, len(pkg.Imports))
			for i, imp := range pkg.Imports {
				imports[i] = localImportForm(imp, modulePath)
			}

			packages[localPath] = packageInfo{localPath: localPath, imports: imports}
			return nil
		})
		if err != nil {
			t.Fatalf("no se pudo recorrer %s: %v", root, err)
		}
	}

	return packages
}

func matchesPrefix(path, prefix string) bool {
	if strings.HasSuffix(prefix, "/") {
		return strings.HasPrefix(path, prefix)
	}
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func edgesFrom(from string) []forbiddenEdge {
	var subset []forbiddenEdge
	for _, edge := range forbiddenEdges {
		if edge.from == from {
			subset = append(subset, edge)
		}
	}
	return subset
}

func assertNoForbiddenEdges(t *testing.T, packages map[string]packageInfo, edges []forbiddenEdge) {
	t.Helper()

	for _, pkg := range packages {
		for _, edge := range edges {
			if !matchesPrefix(pkg.localPath, edge.from) {
				continue
			}
			for _, imp := range pkg.imports {
				if !matchesPrefix(imp, edge.to) {
					continue
				}
				t.Errorf("%s importa %s\n  regla: %s no puede importar %s\n  motivo: %s",
					pkg.localPath, imp, edge.from, edge.to, edge.because)
			}
		}
	}
}

func TestDomainDoesNotDependOnOtherLayers(t *testing.T) {
	packages := discoverPackages(t)
	assertNoForbiddenEdges(t, packages, edgesFrom("internal/model"))
}

func TestServiceDoesNotKnowAboutHTTP(t *testing.T) {
	packages := discoverPackages(t)
	assertNoForbiddenEdges(t, packages, edgesFrom("internal/service"))
}

func TestPersistenceDoesNotLookUpwards(t *testing.T) {
	packages := discoverPackages(t)
	assertNoForbiddenEdges(t, packages, edgesFrom("internal/persistence"))
}

func TestControllerReachesDataThroughTheService(t *testing.T) {
	packages := discoverPackages(t)
	assertNoForbiddenEdges(t, packages, edgesFrom("internal/controller"))
}

func TestAdaptersDoNotDependOnLayersAbove(t *testing.T) {
	packages := discoverPackages(t)
	assertNoForbiddenEdges(t, packages, edgesFrom("internal/adapters"))
}

func TestDTOOnlyDependsOnTheDomain(t *testing.T) {
	packages := discoverPackages(t)
	assertNoForbiddenEdges(t, packages, edgesFrom("internal/dto"))
}

func TestEveryInternalPackageDeclaresItsLayer(t *testing.T) {
	packages := discoverPackages(t)

	topLevelLayers := map[string]bool{}
	for localPath := range packages {
		rest, ok := strings.CutPrefix(localPath, "internal/")
		if !ok {
			continue
		}
		topLevel, _, _ := strings.Cut(rest, "/")
		topLevelLayers[topLevel] = true
	}

	for topLevel := range topLevelLayers {
		if _, declared := knownLayers[topLevel]; !declared {
			t.Errorf("internal/%s no está declarado en knownLayers: hay que decidir a qué capa pertenece", topLevel)
		}
	}
}

func TestProductionCodeDoesNotImportTestHelpers(t *testing.T) {
	packages := discoverPackages(t)

	forbiddenHelpers := []string{"internal/testsupport", "internal/testutil"}

	for _, pkg := range packages {
		for _, imp := range pkg.imports {
			for _, helper := range forbiddenHelpers {
				if !matchesPrefix(imp, helper) {
					continue
				}
				t.Errorf("%s importa %s\n  regla: el código de producción no puede importar helpers de test",
					pkg.localPath, imp)
			}
		}
	}
}
