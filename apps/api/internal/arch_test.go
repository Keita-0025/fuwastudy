package internal_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const apiModulePrefix = "github.com/Keita-0025/fuwastudy/apps/api"

var businessModuleAllowedDeps = map[string][]string{
	"character":  {},
	"curriculum": {},
	"pdca":       {"curriculum"},
	"analytics":  {"curriculum", "pdca"},
	"reward":     {"character", "curriculum"},
	"family":     {"analytics"},
}

var allowedInfraModules = map[string]bool{
	"platform": true,
	"httpapi":  true,
	"app":      true,
}

var forbiddenBusinessPrefixes = []string{
	apiModulePrefix + "/internal/platform",
	apiModulePrefix + "/internal/httpapi",
	"net/http",
	"database/sql",
	"github.com/jackc/pgx",
	"github.com/lib/pq",
	"gorm.io",
	"entgo.io",
	"github.com/jmoiron/sqlx",
	"github.com/mattn/go-sqlite3",
	"modernc.org/sqlite",
	"github.com/go-chi",
	"github.com/aws",
	"github.com/supabase",
	"github.com/supabase-community",
	"github.com/line",
	"math/rand",
	"math/rand/v2",
	"crypto/rand",
}

type packageInfo struct {
	ImportPath string   `json:"ImportPath"`
	Imports    []string `json:"Imports"`
	Deps       []string `json:"Deps"`
}

func loadWorkspacePackages(t *testing.T) []packageInfo {
	t.Helper()
	cmd := exec.Command("go", "list", "-deps", "-json", "./...")
	cmd.Dir = ".."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list failed: %v\n%s", err, string(out))
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	seen := map[string]bool{}
	var pkgs []packageInfo
	for {
		var p packageInfo
		err := dec.Decode(&p)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("decode go list json: %v", err)
		}
		if seen[p.ImportPath] {
			continue
		}
		seen[p.ImportPath] = true
		pkgs = append(pkgs, p)
	}
	return pkgs
}

func validateArchitecture(pkgs []packageInfo) []string {
	var violations []string
	moduleEdges := map[string][]string{}
	pkgByPath := make(map[string]packageInfo, len(pkgs))
	for _, p := range pkgs {
		pkgByPath[p.ImportPath] = p
	}

	internalPrefix := apiModulePrefix + "/internal/"
	for _, p := range pkgs {
		if !strings.HasPrefix(p.ImportPath, internalPrefix) {
			continue
		}
		rest := strings.TrimPrefix(p.ImportPath, internalPrefix)
		parts := strings.Split(rest, "/")
		top := parts[0]

		if allowedInfraModules[top] {
			continue
		}
		if _, isBusiness := businessModuleAllowedDeps[top]; !isBusiness {
			violations = append(violations, fmt.Sprintf("unregistered internal package %s must be declared in businessModuleAllowedDeps or allowedInfraModules", p.ImportPath))
			continue
		}
		if len(parts) == 2 && parts[1] == "postgres" {
			violations = append(violations, validatePostgresAdapter(top, p)...)
			continue
		}
		if len(parts) > 2 && parts[1] == "postgres" {
			violations = append(violations, fmt.Sprintf("disallowed nested postgres adapter package %s", p.ImportPath))
			continue
		}
		violations = append(violations, validateBusinessPackage(top, p, pkgByPath, moduleEdges)...)
	}

	violations = append(violations, detectModuleCycles(moduleEdges)...)
	return violations
}

func validateBusinessPackage(mod string, p packageInfo, pkgByPath map[string]packageInfo, moduleEdges map[string][]string) []string {
	var violations []string
	allowedDirect := businessModuleAllowedDeps[mod]
	allowedTransitive := computeTransitiveClosure(mod)

	for _, imp := range p.Imports {
		if matchesForbiddenBusinessDep(imp) {
			violations = append(violations, fmt.Sprintf("business module %s (%s) directly imports forbidden package %s", mod, p.ImportPath, imp))
		}
		if targetMod, ok := businessModuleOwner(imp); ok && targetMod != mod {
			moduleEdges[mod] = append(moduleEdges[mod], targetMod)
			if !slices.Contains(allowedDirect, targetMod) {
				violations = append(violations, fmt.Sprintf("business module %s (%s) has disallowed direct module dependency on %s", mod, p.ImportPath, targetMod))
			}
		}
		if _, isPG := postgresAdapterOwner(imp); isPG {
			violations = append(violations, fmt.Sprintf("business module %s (%s) directly imports postgres adapter %s", mod, p.ImportPath, imp))
		}
	}

	for _, dep := range p.Deps {
		if matchesForbiddenBusinessDep(dep) && !isStdlibCryptoRandV2Plumbing(p, dep, pkgByPath) {
			violations = append(violations, fmt.Sprintf("business module %s (%s) transitively depends on forbidden package %s", mod, p.ImportPath, dep))
		}
		if targetMod, ok := businessModuleOwner(dep); ok && targetMod != mod {
			if !allowedTransitive[targetMod] {
				violations = append(violations, fmt.Sprintf("business module %s (%s) has disallowed transitive module dependency on %s", mod, p.ImportPath, targetMod))
			}
		}
		if _, isPG := postgresAdapterOwner(dep); isPG {
			violations = append(violations, fmt.Sprintf("business module %s (%s) transitively depends on postgres adapter %s", mod, p.ImportPath, dep))
		}
	}

	return violations
}

// Go 1.24 stdlib crypto/sha256 pulls in math/rand/v2 solely via crypto/internal/randutil.
func isStdlibCryptoRandV2Plumbing(root packageInfo, dep string, pkgByPath map[string]packageInfo) bool {
	if dep != "math/rand/v2" || !slices.Contains(root.Deps, "crypto/internal/randutil") {
		return false
	}
	if slices.Contains(root.Imports, "math/rand/v2") {
		return false
	}
	for _, d := range root.Deps {
		if isStdlibPackage(d) {
			continue
		}
		info, ok := pkgByPath[d]
		if !ok || slices.Contains(info.Imports, "math/rand/v2") {
			return false
		}
	}
	return true
}

func validatePostgresAdapter(ownerMod string, p packageInfo) []string {
	var violations []string
	ownerImport := apiModulePrefix + "/internal/" + ownerMod

	for _, imp := range p.Imports {
		if imp == ownerImport || isStdlibPackage(imp) || matchesPrefix(imp, "github.com/jackc/pgx") {
			continue
		}
		violations = append(violations, fmt.Sprintf("postgres adapter internal/%s/postgres imports disallowed package %s", ownerMod, imp))
	}

	for _, dep := range p.Deps {
		if otherMod, ok := postgresAdapterOwner(dep); ok && otherMod != ownerMod {
			violations = append(violations, fmt.Sprintf("postgres adapter internal/%s/postgres depends on another postgres adapter internal/%s/postgres", ownerMod, otherMod))
		}
	}

	return violations
}

func detectModuleCycles(edges map[string][]string) []string {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := map[string]int{}
	var violations []string

	var dfs func(node string, stack []string)
	dfs = func(node string, stack []string) {
		state[node] = visiting
		nextStack := append(stack, node)
		for _, neighbor := range edges[node] {
			switch state[neighbor] {
			case visiting:
				violations = append(violations, fmt.Sprintf("module dependency cycle detected: %s -> %s", strings.Join(nextStack, " -> "), neighbor))
			case unvisited:
				dfs(neighbor, nextStack)
			}
		}
		state[node] = visited
	}

	nodes := make([]string, 0, len(edges))
	for k := range edges {
		nodes = append(nodes, k)
	}
	slices.Sort(nodes)
	for _, n := range nodes {
		if state[n] == unvisited {
			dfs(n, nil)
		}
	}
	return violations
}

func computeTransitiveClosure(mod string) map[string]bool {
	visited := map[string]bool{}
	var walk func(cur string)
	walk = func(cur string) {
		for _, next := range businessModuleAllowedDeps[cur] {
			if visited[next] {
				continue
			}
			visited[next] = true
			walk(next)
		}
	}
	walk(mod)
	return visited
}

func businessModuleOwner(importPath string) (string, bool) {
	prefix := apiModulePrefix + "/internal/"
	if !strings.HasPrefix(importPath, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(importPath, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) >= 2 && parts[1] == "postgres" {
		return "", false
	}
	if _, ok := businessModuleAllowedDeps[parts[0]]; !ok {
		return "", false
	}
	return parts[0], true
}

func postgresAdapterOwner(importPath string) (string, bool) {
	prefix := apiModulePrefix + "/internal/"
	if !strings.HasPrefix(importPath, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(importPath, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[1] != "postgres" {
		return "", false
	}
	if _, ok := businessModuleAllowedDeps[parts[0]]; !ok {
		return "", false
	}
	return parts[0], true
}

func matchesForbiddenBusinessDep(dep string) bool {
	for _, pref := range forbiddenBusinessPrefixes {
		if matchesPrefix(dep, pref) {
			return true
		}
	}
	return false
}

func matchesPrefix(pkg, prefix string) bool {
	return pkg == prefix || strings.HasPrefix(pkg, prefix+"/")
}

func isStdlibPackage(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

func TestArchitectureBoundaries(t *testing.T) {
	pkgs := loadWorkspacePackages(t)
	if len(pkgs) == 0 {
		t.Fatal("expected non-empty package list from go list")
	}
	if violations := validateArchitecture(pkgs); len(violations) > 0 {
		t.Fatalf("architecture boundary violations found:\n- %s", strings.Join(violations, "\n- "))
	}
}

func TestArchitectureValidatorCatchesForbiddenDirectImports(t *testing.T) {
	cases := []struct {
		name      string
		forbidden string
	}{
		{"platform", apiModulePrefix + "/internal/platform"},
		{"httpapi", apiModulePrefix + "/internal/httpapi"},
		{"net_http", "net/http"},
		{"database_sql", "database/sql"},
		{"pgx", "github.com/jackc/pgx/v5/pgxpool"},
		{"chi", "github.com/go-chi/chi/v5"},
		{"aws", "github.com/aws/aws-sdk-go-v2/service/s3"},
		{"supabase", "github.com/supabase-community/supabase-go"},
		{"line", "github.com/line/line-bot-sdk-go/v8"},
		{"math_rand", "math/rand"},
		{"math_rand_v2", "math/rand/v2"},
		{"crypto_rand", "crypto/rand"},
		{"postgres_adapter", apiModulePrefix + "/internal/pdca/postgres"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pkgs := []packageInfo{
				{
					ImportPath: apiModulePrefix + "/internal/pdca",
					Imports:    []string{tc.forbidden},
					Deps:       []string{tc.forbidden},
				},
			}
			violations := validateArchitecture(pkgs)
			if len(violations) == 0 {
				t.Fatalf("expected direct import of %s to be rejected", tc.forbidden)
			}
		})
	}
}

func TestArchitectureValidatorCatchesForbiddenTransitiveImports(t *testing.T) {
	pkgs := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/curriculum",
			Imports:    []string{"encoding/json"},
			Deps:       []string{"encoding/json", "database/sql", apiModulePrefix + "/internal/platform", "crypto/rand", "math/rand/v2"},
		},
	}
	violations := validateArchitecture(pkgs)
	if len(violations) < 4 {
		t.Fatalf("expected 4 transitive violations, got %d: %v", len(violations), violations)
	}

	helperRandV2 := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/family",
			Imports:    []string{"crypto/sha256", "example.com/helper"},
			Deps:       []string{"crypto/sha256", "crypto/internal/randutil", "example.com/helper", "math/rand/v2"},
		},
		{
			ImportPath: "example.com/helper",
			Imports:    []string{"math/rand/v2"},
			Deps:       []string{"math/rand/v2"},
		},
	}
	if v := validateArchitecture(helperRandV2); len(v) == 0 {
		t.Fatal("expected non-stdlib transitive math/rand/v2 dependency to be caught")
	}
}

func TestArchitectureValidatorCatchesReverseEdgesAndCycles(t *testing.T) {
	reversePkgs := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/curriculum",
			Imports:    []string{apiModulePrefix + "/internal/pdca"},
			Deps:       []string{apiModulePrefix + "/internal/pdca"},
		},
	}
	if violations := validateArchitecture(reversePkgs); len(violations) == 0 {
		t.Fatal("expected reverse edge curriculum -> pdca to be caught")
	}

	cyclePkgs := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/pdca",
			Imports:    []string{apiModulePrefix + "/internal/analytics"},
			Deps:       []string{apiModulePrefix + "/internal/analytics", apiModulePrefix + "/internal/pdca"},
		},
		{
			ImportPath: apiModulePrefix + "/internal/analytics",
			Imports:    []string{apiModulePrefix + "/internal/pdca"},
			Deps:       []string{apiModulePrefix + "/internal/pdca", apiModulePrefix + "/internal/analytics"},
		},
	}
	violations := validateArchitecture(cyclePkgs)
	hasCycleMsg := false
	for _, v := range violations {
		if strings.Contains(v, "cycle") {
			hasCycleMsg = true
			break
		}
	}
	if !hasCycleMsg {
		t.Fatalf("expected cycle detection violation, got: %v", violations)
	}
}

func TestArchitectureValidatorCatchesCrossModulePostgresImports(t *testing.T) {
	crossAdapter := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/pdca/postgres",
			Imports: []string{
				apiModulePrefix + "/internal/pdca",
				apiModulePrefix + "/internal/family/postgres",
			},
			Deps: []string{
				apiModulePrefix + "/internal/pdca",
				apiModulePrefix + "/internal/family/postgres",
			},
		},
	}
	if violations := validateArchitecture(crossAdapter); len(violations) == 0 {
		t.Fatal("expected cross-module postgres adapter import to be caught")
	}

	otherModule := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/pdca/postgres",
			Imports: []string{
				apiModulePrefix + "/internal/pdca",
				apiModulePrefix + "/internal/reward",
			},
			Deps: []string{
				apiModulePrefix + "/internal/pdca",
				apiModulePrefix + "/internal/reward",
			},
		},
	}
	if violations := validateArchitecture(otherModule); len(violations) == 0 {
		t.Fatal("expected postgres adapter importing foreign business module to be caught")
	}
}

func TestArchitectureValidatorFailsClosedOnUnregisteredAndSubpackages(t *testing.T) {
	unregistered := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/billing",
			Imports:    []string{"fmt"},
			Deps:       []string{"fmt"},
		},
	}
	if violations := validateArchitecture(unregistered); len(violations) == 0 {
		t.Fatal("expected unregistered internal/billing module to be rejected")
	}

	subpkgBypass := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/pdca/helper",
			Imports:    []string{"github.com/jackc/pgx/v5"},
			Deps:       []string{"github.com/jackc/pgx/v5"},
		},
	}
	if violations := validateArchitecture(subpkgBypass); len(violations) == 0 {
		t.Fatal("expected business subpackage importing pgx to be rejected")
	}

	nestedPG := []packageInfo{
		{
			ImportPath: apiModulePrefix + "/internal/pdca/postgres/sub",
			Imports:    []string{apiModulePrefix + "/internal/pdca"},
			Deps:       []string{apiModulePrefix + "/internal/pdca"},
		},
	}
	if violations := validateArchitecture(nestedPG); len(violations) == 0 {
		t.Fatal("expected nested postgres adapter package to be rejected")
	}
}
