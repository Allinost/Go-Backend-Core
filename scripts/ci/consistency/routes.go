package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	routePrefix         = "/api/v1/"
	supportedBasePath   = "/api/v1"
	routeBaselineSchema = 1
)

var httpMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "DELETE": true,
	"PATCH": true, "HEAD": true, "OPTIONS": true,
}

// Route 表示一条实际注册的 API 路由（路径已规范化为 Swagger 风格 {param}，并去掉 basePath）。
type Route struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Source string `json:"source,omitempty"`
}

type swaggerSpec struct {
	BasePath string
	Paths    map[string]map[string]bool // path -> uppercase methods
}

// routeBaseline 固定当前已确认的 Swagger/路由计数，以及尚未补充 Swagger 注解的历史缺口。
type routeBaseline struct {
	SchemaVersion int            `json:"schema_version"`
	Description   string         `json:"description"`
	Expected      routeExpect    `json:"expected"`
	AllowedGaps   []allowedRoute `json:"allowed_missing_from_swagger"`
}

type routeExpect struct {
	SwaggerPaths      int `json:"swagger_paths"`
	SwaggerOperations int `json:"swagger_operations"`
	RoutePaths        int `json:"route_paths"`
	RouteOperations   int `json:"route_operations"`
}

type allowedRoute struct {
	Path    string   `json:"path"`
	Methods []string `json:"methods"`
	Reason  string   `json:"reason"`
}

type routeCheckResult struct {
	SwaggerPaths       int          `json:"swagger_paths"`
	SwaggerOperations  int          `json:"swagger_operations"`
	RoutePaths         int          `json:"route_paths"`
	RouteOperations    int          `json:"route_operations"`
	Baseline           routeExpect  `json:"baseline"`
	MissingInCode      []string     `json:"missing_in_code"`
	UnexpectedUndoc    []string     `json:"unexpected_missing_from_swagger"`
	AllowedUndoc       []string     `json:"allowed_missing_from_swagger"`
	StaleAllowed       []string     `json:"stale_allowed_missing_from_swagger"`
	MethodMismatches   []methodDiff `json:"method_mismatches"`
	BaselineCountDrift bool         `json:"baseline_count_drift"`
	OK                 bool         `json:"ok"`
	BaselineUpdated    bool         `json:"baseline_updated,omitempty"`
	BaselinePath       string       `json:"baseline_path"`
	SwaggerPath        string       `json:"swagger_path"`
}

type methodDiff struct {
	Path        string   `json:"path"`
	Swagger     []string `json:"swagger_methods"`
	Actual      []string `json:"actual_methods"`
	MissingCode []string `json:"missing_in_code,omitempty"`
	Undoc       []string `json:"extra_in_code,omitempty"`
}

func runRoutes(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("routes", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "仓库根目录（默认自动向上查找 go.mod）")
	swaggerFlag := fs.String("swagger", "api/swagger/swagger.yaml", "Swagger YAML 路径（相对仓库根目录）")
	baselineFlag := fs.String("baseline", defaultRouteBaseline, "路由/Swagger 基线 JSON 路径（相对仓库根目录）")
	update := fs.Bool("update-baseline", false, "按当前路由与 Swagger 重新生成基线文件")
	asJSON := fs.Bool("json", false, "以 JSON 输出结果")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, err := resolveRoot(*rootFlag)
	if err != nil {
		fmt.Fprintln(stderr, "错误:", err)
		return 1
	}
	swaggerPath := resolvePath(root, *swaggerFlag)
	baselinePath := resolvePath(root, *baselineFlag)

	spec, err := parseSwagger(swaggerPath)
	if err != nil {
		fmt.Fprintln(stderr, "解析 Swagger 失败:", err)
		return 1
	}
	if spec.BasePath != supportedBasePath {
		fmt.Fprintf(stderr, "错误: Swagger basePath=%q，检查器期望 %q\n", spec.BasePath, supportedBasePath)
		return 1
	}

	routes, err := scanRegisteredRoutes(root)
	if err != nil {
		fmt.Fprintln(stderr, "扫描模块路由失败:", err)
		return 1
	}

	actual := routesToSet(routes)
	swagger := spec.Paths

	var baseline routeBaseline
	baselineExists := true
	if data, readErr := os.ReadFile(baselinePath); readErr == nil {
		if err := json.Unmarshal(data, &baseline); err != nil {
			fmt.Fprintf(stderr, "解析路由基线 %s 失败: %v\n", baselinePath, err)
			return 1
		}
	} else if errors.Is(readErr, os.ErrNotExist) {
		baselineExists = false
	} else {
		fmt.Fprintf(stderr, "读取路由基线 %s 失败: %v\n", baselinePath, readErr)
		return 1
	}

	res := compareRoutes(actual, swagger)
	res.BaselinePath = displayPath(root, baselinePath)
	res.SwaggerPath = displayPath(root, swaggerPath)

	if *update {
		oldAllowed := map[string]string{}
		if baselineExists {
			for _, g := range baseline.AllowedGaps {
				oldAllowed[g.Path] = g.Reason
			}
		}
		newBaseline := buildRouteBaseline(res, routes, swagger, oldAllowed)
		if err := writeJSONFile(baselinePath, newBaseline); err != nil {
			fmt.Fprintln(stderr, "写入路由基线失败:", err)
			return 1
		}
		res = compareRoutes(actual, swagger)
		res.BaselinePath = displayPath(root, baselinePath)
		res.SwaggerPath = displayPath(root, swaggerPath)
		res.Baseline = newBaseline.Expected
		applyRouteAllowed(&res, newBaseline)
		res.BaselineUpdated = true
		res.BaselineCountDrift = false
		res.OK = len(res.MissingInCode) == 0 && len(res.UnexpectedUndoc) == 0 &&
			len(res.StaleAllowed) == 0 && len(res.MethodMismatches) == 0
	} else {
		if !baselineExists {
			fmt.Fprintf(stderr, "错误: 路由基线文件不存在: %s（确认后可用 --update-baseline 生成）\n", baselinePath)
			return 1
		}
		res.Baseline = baseline.Expected
		res.BaselineCountDrift = baseline.Expected.SwaggerPaths != res.SwaggerPaths ||
			baseline.Expected.SwaggerOperations != res.SwaggerOperations ||
			baseline.Expected.RoutePaths != res.RoutePaths ||
			baseline.Expected.RouteOperations != res.RouteOperations
		applyRouteAllowed(&res, baseline)
		res.OK = len(res.MissingInCode) == 0 &&
			len(res.UnexpectedUndoc) == 0 &&
			len(res.StaleAllowed) == 0 &&
			len(res.MethodMismatches) == 0 &&
			!res.BaselineCountDrift
	}

	if *asJSON {
		if err := writeJSON(stdout, res); err != nil {
			fmt.Fprintln(stderr, "输出 JSON 失败:", err)
			return 1
		}
	} else {
		printRouteResult(stdout, res)
	}
	if !res.OK {
		return 1
	}
	return 0
}

func resolveRoot(flagValue string) (string, error) {
	if flagValue != "" {
		abs, err := filepath.Abs(flagValue)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(filepath.Join(abs, "go.mod")); err != nil {
			return "", fmt.Errorf("%s 下未找到 go.mod", abs)
		}
		return abs, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("未找到 go.mod，请在仓库根目录运行或传入 --root")
		}
		dir = parent
	}
}

func resolvePath(root, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, filepath.FromSlash(p))
}

func displayPath(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(rel)
}

func routesToSet(routes []Route) map[string]map[string]bool {
	set := make(map[string]map[string]bool)
	for _, r := range routes {
		if set[r.Path] == nil {
			set[r.Path] = make(map[string]bool)
		}
		set[r.Path][strings.ToUpper(r.Method)] = true
	}
	return set
}

func compareRoutes(actual, swagger map[string]map[string]bool) routeCheckResult {
	res := routeCheckResult{
		SwaggerPaths:      len(swagger),
		SwaggerOperations: countOperations(swagger),
		RoutePaths:        len(actual),
		RouteOperations:   countOperations(actual),
		MissingInCode:     []string{},
		UnexpectedUndoc:   []string{},
		AllowedUndoc:      []string{},
		StaleAllowed:      []string{},
		MethodMismatches:  []methodDiff{},
	}
	allPaths := map[string]bool{}
	for p := range actual {
		allPaths[p] = true
	}
	for p := range swagger {
		allPaths[p] = true
	}
	for p := range allPaths {
		a := actual[p]
		s := swagger[p]
		var missingInCode, extraInCode []string
		for m := range s {
			if !a[m] {
				missingInCode = append(missingInCode, m)
				res.MissingInCode = append(res.MissingInCode, m+" "+p)
			}
		}
		for m := range a {
			if !s[m] {
				extraInCode = append(extraInCode, m)
				res.UnexpectedUndoc = append(res.UnexpectedUndoc, m+" "+p)
			}
		}
		if len(s) > 0 && len(a) > 0 && (len(missingInCode) > 0 || len(extraInCode) > 0) {
			sort.Strings(missingInCode)
			sort.Strings(extraInCode)
			sort.Strings(res.MissingInCode)
			res.MethodMismatches = append(res.MethodMismatches, methodDiff{
				Path:        p,
				Swagger:     sortedKeys(s),
				Actual:      sortedKeys(a),
				MissingCode: missingInCode,
				Undoc:       extraInCode,
			})
		}
	}
	sort.Strings(res.MissingInCode)
	sort.Strings(res.UnexpectedUndoc)
	sort.Slice(res.MethodMismatches, func(i, j int) bool { return res.MethodMismatches[i].Path < res.MethodMismatches[j].Path })
	return res
}

func applyRouteAllowed(res *routeCheckResult, baseline routeBaseline) {
	allowedSet := map[string]bool{}
	knownReason := map[string]string{}
	for _, gap := range baseline.AllowedGaps {
		for _, m := range gap.Methods {
			key := strings.ToUpper(m) + " " + gap.Path
			allowedSet[key] = true
			knownReason[key] = gap.Reason
		}
	}

	extraSet := map[string]bool{}
	for _, item := range res.UnexpectedUndoc {
		extraSet[item] = true
	}
	unexpected := []string{}
	allowed := []string{}
	for _, item := range res.UnexpectedUndoc {
		if allowedSet[item] {
			allowed = append(allowed, item)
		} else {
			unexpected = append(unexpected, item)
		}
	}
	for _, item := range res.MissingInCode {
		extraSet[item] = true
	}
	stale := []string{}
	for item := range allowedSet {
		if !extraSet[item] {
			stale = append(stale, item)
		}
	}
	sort.Strings(unexpected)
	sort.Strings(allowed)
	sort.Strings(stale)
	res.UnexpectedUndoc = unexpected
	res.AllowedUndoc = allowed
	res.StaleAllowed = stale

	// allowed gap 仅表示“代码有、Swagger 无”，不能覆盖 method mismatch 中的额外方法之外的差异。
	// 过滤 method mismatch：若仅包含已允许的 Swagger 缺失项，也应报错，因此不删除；
	// 但若路径完整存在于双方且仅 code 多余方法且在 allowed，也归入 allowed 逻辑。
	filtered := res.MethodMismatches[:0]
	for _, mm := range res.MethodMismatches {
		if len(mm.MissingCode) == 0 {
			onlyAllowed := true
			for _, m := range mm.Undoc {
				if !allowedSet[m+" "+mm.Path] {
					onlyAllowed = false
					break
				}
			}
			if onlyAllowed {
				continue
			}
		}
		filtered = append(filtered, mm)
	}
	res.MethodMismatches = filtered
}

func countOperations(set map[string]map[string]bool) int {
	total := 0
	for _, methods := range set {
		total += len(methods)
	}
	return total
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func buildRouteBaseline(res routeCheckResult, routes []Route, swagger map[string]map[string]bool, oldReasons map[string]string) routeBaseline {
	actual := routesToSet(routes)
	extrasByPath := map[string]map[string]bool{}
	for p, methods := range actual {
		for m := range methods {
			if !swagger[p][m] {
				if extrasByPath[p] == nil {
					extrasByPath[p] = map[string]bool{}
				}
				extrasByPath[p][m] = true
			}
		}
	}
	paths := make([]string, 0, len(extrasByPath))
	for p := range extrasByPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	gaps := make([]allowedRoute, 0, len(paths))
	for _, p := range paths {
		reason := oldReasons[p]
		if reason == "" {
			reason = defaultGapReason(p)
		}
		gaps = append(gaps, allowedRoute{
			Path:    p,
			Methods: sortedKeys(extrasByPath[p]),
			Reason:  reason,
		})
	}
	return routeBaseline{
		SchemaVersion: routeBaselineSchema,
		Description:   "API 路由与 api/swagger/swagger.yaml paths/methods 一致性基线；allowed_missing_from_swagger 仅记录已确认的历史未注解路由，新增缺口必须补齐 Swagger 或显式更新基线。",
		Expected: routeExpect{
			SwaggerPaths:      res.SwaggerPaths,
			SwaggerOperations: res.SwaggerOperations,
			RoutePaths:        res.RoutePaths,
			RouteOperations:   res.RouteOperations,
		},
		AllowedGaps: gaps,
	}
}

func defaultGapReason(path string) string {
	switch {
	case strings.HasPrefix(path, "/developmentmanager/"):
		return "DevelopmentManager V3 PM/任务/风险/发布/基线等路由已实现但尚未补充 Swagger 注解（历史缺口，纳入基线防止继续漂移）"
	case strings.HasPrefix(path, "/zzz-asset/"):
		return "资产模块基础 CRUD/报表/汇率/图表偏好等路由已实现但尚未补充 Swagger 注解（子域 goals/wealth/rebalance/financehealth/retirement 已文档化）"
	case strings.HasPrefix(path, "/goodser-catalog/"):
		return "Goodser 商品目录模块路由已实现但尚未补充 Swagger 注解（历史缺口）"
	case strings.HasPrefix(path, "/auth/"):
		return "OpenClaw 专用 API Key 端点已实现但尚未补充 Swagger 注解（历史缺口）"
	default:
		return "代码已注册但 api/swagger/swagger.yaml 暂未收录（补充/更新注解后重新生成 Swagger 并移除该允许项）"
	}
}

func printRouteResult(w io.Writer, res routeCheckResult) {
	fmt.Fprintln(w, "==> 路由 ↔ Swagger 一致性检查")
	fmt.Fprintf(w, "  Swagger: paths=%d operations=%d（基线 paths=%d operations=%d）\n",
		res.SwaggerPaths, res.SwaggerOperations, res.Baseline.SwaggerPaths, res.Baseline.SwaggerOperations)
	fmt.Fprintf(w, "  路由:    paths=%d operations=%d（基线 paths=%d operations=%d）\n",
		res.RoutePaths, res.RouteOperations, res.Baseline.RoutePaths, res.Baseline.RouteOperations)
	fmt.Fprintf(w, "  Swagger 有但代码缺失: %d\n", len(res.MissingInCode))
	fmt.Fprintf(w, "  代码有但 Swagger 未收录: 允许基线=%d，未允许=%d\n", len(res.AllowedUndoc), len(res.UnexpectedUndoc))
	fmt.Fprintf(w, "  基线中已失效的允许项: %d\n", len(res.StaleAllowed))
	fmt.Fprintf(w, "  HTTP 方法不匹配路径: %d\n", len(res.MethodMismatches))
	if res.BaselineUpdated {
		fmt.Fprintln(w, "  基线已更新。")
	}
	if res.BaselineCountDrift {
		fmt.Fprintf(w, "  基线计数已漂移；请确认变更后更新基线: go run ./scripts/ci/consistency routes --update-baseline\n")
	}
	if len(res.MissingInCode) > 0 {
		fmt.Fprintln(w, "  缺失（Swagger 声明但代码未注册）:")
		for _, item := range res.MissingInCode {
			fmt.Fprintf(w, "    - %s\n", item)
		}
	}
	if len(res.UnexpectedUndoc) > 0 {
		fmt.Fprintln(w, "  未允许的未文档化路由（代码有、Swagger 无）:")
		for _, item := range res.UnexpectedUndoc {
			fmt.Fprintf(w, "    + %s\n", item)
		}
	}
	if len(res.StaleAllowed) > 0 {
		fmt.Fprintln(w, "  基线允许项已失效（路由已补齐或删除，请更新基线）:")
		for _, item := range res.StaleAllowed {
			fmt.Fprintf(w, "    ! %s\n", item)
		}
	}
	if len(res.MethodMismatches) > 0 {
		fmt.Fprintln(w, "  HTTP 方法不匹配:")
		for _, mm := range res.MethodMismatches {
			fmt.Fprintf(w, "    ~ %s swagger=%v actual=%v\n", mm.Path, mm.Swagger, mm.Actual)
		}
	}
	if res.OK {
		fmt.Fprintln(w, "  OK")
	} else {
		fmt.Fprintln(w, "  FAILED")
	}
}

func parseSwagger(path string) (*swaggerSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(data), "\n")
	spec := &swaggerSpec{Paths: map[string]map[string]bool{}}
	inPaths := false
	currentPath := ""
	for idx, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		if !strings.HasPrefix(line, " ") && strings.HasPrefix(line, "basePath:") {
			spec.BasePath = strings.TrimSpace(strings.TrimPrefix(line, "basePath:"))
			if unq, err := strconv.Unquote(spec.BasePath); err == nil {
				spec.BasePath = unq
			}
			continue
		}
		if !strings.HasPrefix(line, " ") {
			if strings.TrimSpace(line) == "paths:" {
				inPaths = true
				currentPath = ""
				continue
			}
			if inPaths && strings.TrimSpace(line) != "" {
				inPaths = false
				currentPath = ""
			}
			continue
		}
		if !inPaths {
			continue
		}
		// path key: exactly 2 spaces indentation, starts with '/'
		if strings.HasPrefix(line, "  /") && !strings.HasPrefix(line, "    ") {
			key := strings.TrimSpace(line)
			if !strings.HasSuffix(key, ":") {
				return nil, fmt.Errorf("swagger 第 %d 行 path 缺少冒号: %q", idx+1, raw)
			}
			key = strings.TrimSuffix(key, ":")
			if strings.HasPrefix(key, "\"") {
				if unq, err := strconv.Unquote(key); err == nil {
					key = unq
				}
			}
			currentPath = key
			if spec.Paths[currentPath] == nil {
				spec.Paths[currentPath] = map[string]bool{}
			}
			continue
		}
		// method key: exactly 4 spaces indentation
		if currentPath != "" && strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "      ") {
			key := strings.TrimSpace(line)
			if strings.HasSuffix(key, ":") {
				method := strings.ToUpper(strings.TrimSuffix(key, ":"))
				if httpMethods[method] {
					spec.Paths[currentPath][method] = true
				}
			}
		}
	}
	if len(spec.Paths) == 0 {
		return nil, fmt.Errorf("%s 未解析到任何 paths", path)
	}
	return spec, nil
}

func writeJSONFile(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// ---------------------------------------------------------------------------
// 静态 AST 路由枚举（不执行任何模块 Init，不连接 DB / Redis / RustFS）
// ---------------------------------------------------------------------------

type pkgLoader struct {
	root       string
	modulePath string
	fset       *token.FileSet
	pkgs       map[string]*pkgInfo
}

type pkgInfo struct {
	importPath string
	dir        string
	files      []*fileInfo
	funcs      map[string]*ast.FuncDecl
	recvs      map[string]*ast.FuncDecl
}

type fileInfo struct {
	path    string
	astFile *ast.File
	imports map[string]string // alias -> import path
}

type routeEnv struct {
	groups  map[string]string // group variable -> path prefix
	dynamic map[string]string // loop/alias variable -> placeholder segment (e.g. {provider})
}

func (e routeEnv) clone() routeEnv {
	c := routeEnv{groups: make(map[string]string, len(e.groups)), dynamic: make(map[string]string, len(e.dynamic))}
	for k, v := range e.groups {
		c.groups[k] = v
	}
	for k, v := range e.dynamic {
		c.dynamic[k] = v
	}
	return c
}

type routeCtx struct {
	importPath string
	recvType   string
	funcName   string
	file       *fileInfo
	prefix     string
	depth      int
}

type routeCollector struct {
	loader  *pkgLoader
	routes  map[string]Route // "METHOD path" -> Route
	sources map[string]string
	stack   map[string]bool
}

func scanRegisteredRoutes(root string) ([]Route, error) {
	modulePath, err := readModulePath(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	loader := &pkgLoader{
		root:       root,
		modulePath: modulePath,
		fset:       token.NewFileSet(),
		pkgs:       map[string]*pkgInfo{},
	}
	moduleImports, err := discoverModulesFromMain(loader, filepath.Join(root, "cmd", "server", "main.go"))
	if err != nil {
		return nil, err
	}
	collector := &routeCollector{
		loader:  loader,
		routes:  map[string]Route{},
		sources: map[string]string{},
		stack:   map[string]bool{},
	}
	moduleNames := map[string]string{}
	for _, importPath := range moduleImports {
		pi, err := loader.loadPackage(importPath)
		if err != nil {
			return nil, err
		}
		if pi.recvs["Module.RegisterRoutes"] == nil {
			return nil, fmt.Errorf("模块 %s 缺少 Module.RegisterRoutes 方法", importPath)
		}
		name, err := resolveModuleName(pi)
		if err != nil {
			return nil, fmt.Errorf("解析模块 %s 的 Name() 失败: %w", importPath, err)
		}
		if prev, exists := moduleNames[name]; exists {
			return nil, fmt.Errorf("模块名称重复 %q: %s 与 %s", name, prev, importPath)
		}
		moduleNames[name] = importPath
		if err := collector.collectFunc(importPath, "Module", "RegisterRoutes", routePrefix+name, 0); err != nil {
			return nil, err
		}
	}
	out := make([]Route, 0, len(collector.routes))
	for _, r := range collector.routes {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path == out[j].Path {
			return out[i].Method < out[j].Method
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

func readModulePath(goModPath string) (string, error) {
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 2 && fields[0] == "module" {
			return fields[1], nil
		}
	}
	return "", fmt.Errorf("%s 未找到 module 声明", goModPath)
}

func discoverModulesFromMain(loader *pkgLoader, mainPath string) ([]string, error) {
	f, err := parser.ParseFile(loader.fset, mainPath, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", mainPath, err)
	}
	imports := fileImports(f)
	modulesImport := loader.modulePath + "/internal/modules"
	seen := map[string]bool{}
	var out []string
	var inspectErr error
	ast.Inspect(f, func(n ast.Node) bool {
		if inspectErr != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Register" {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || imports[id.Name] != modulesImport {
			return true
		}
		for _, arg := range call.Args {
			imp := moduleImportFromExpr(arg, imports)
			if imp == "" {
				inspectErr = fmt.Errorf("%s: 无法解析 modules.Register 参数类型（第 %d 行）", mainPath, loader.fset.Position(arg.Pos()).Line)
				return false
			}
			if !seen[imp] {
				seen[imp] = true
				out = append(out, imp)
			}
		}
		return true
	})
	if inspectErr != nil {
		return nil, inspectErr
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s 未发现任何 modules.Register 调用", mainPath)
	}
	sort.Strings(out)
	return out, nil
}

func moduleImportFromExpr(expr ast.Expr, imports map[string]string) string {
	switch e := expr.(type) {
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			return moduleImportFromExpr(e.X, imports)
		}
	case *ast.CompositeLit:
		if sel, ok := e.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Module" {
			if id, ok := sel.X.(*ast.Ident); ok {
				return imports[id.Name]
			}
		}
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewModule" {
			if id, ok := sel.X.(*ast.Ident); ok {
				return imports[id.Name]
			}
		}
	}
	return ""
}

func fileImports(f *ast.File) map[string]string {
	imports := map[string]string{}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		alias := filepath.Base(p)
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		if alias == "_" || alias == "." {
			continue
		}
		imports[alias] = p
	}
	return imports
}

func (l *pkgLoader) loadPackage(importPath string) (*pkgInfo, error) {
	if pi, ok := l.pkgs[importPath]; ok {
		return pi, nil
	}
	if !strings.HasPrefix(importPath, l.modulePath+"/") {
		return nil, fmt.Errorf("仅支持加载本仓库模块包: %s", importPath)
	}
	dir := filepath.Join(l.root, filepath.FromSlash(strings.TrimPrefix(importPath, l.modulePath+"/")))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	pi := &pkgInfo{
		importPath: importPath,
		dir:        dir,
		funcs:      map[string]*ast.FuncDecl{},
		recvs:      map[string]*ast.FuncDecl{},
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		f, err := parser.ParseFile(l.fset, path, nil, 0)
		if err != nil {
			return nil, err
		}
		fi := &fileInfo{path: path, astFile: f, imports: fileImports(f)}
		pi.files = append(pi.files, fi)
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if fn.Recv == nil {
				pi.funcs[fn.Name.Name] = fn
			} else if recv := recvTypeName(fn); recv != "" {
				pi.recvs[recv+"."+fn.Name.Name] = fn
			}
		}
	}
	l.pkgs[importPath] = pi
	return pi, nil
}

func recvTypeName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	switch t := fn.Recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name
		}
	case *ast.Ident:
		return t.Name
	}
	return ""
}

func (pi *pkgInfo) fileFor(pos token.Pos) *fileInfo {
	for _, fi := range pi.files {
		if fi.astFile.Pos() <= pos && pos <= fi.astFile.End() {
			return fi
		}
	}
	return nil
}

func resolveModuleName(pi *pkgInfo) (string, error) {
	fn := pi.recvs["Module.Name"]
	if fn == nil || fn.Body == nil {
		return "", errors.New("未找到 Name() 方法")
	}
	var name string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		if !ok || len(ret.Results) == 0 {
			return true
		}
		if lit, ok := stringLiteral(ret.Results[0]); ok {
			name = lit
			return false
		}
		if sel, ok := ret.Results[0].(*ast.SelectorExpr); ok && sel.Sel.Name == "name" {
			if v, ok := resolveNewModuleField(pi, "name"); ok {
				name = v
				return false
			}
		}
		return true
	})
	if name == "" {
		return "", errors.New("Name() 返回值不是可解析字符串字面量")
	}
	return name, nil
}

func resolveNewModuleField(pi *pkgInfo, field string) (string, bool) {
	fn := pi.funcs["NewModule"]
	if fn == nil || fn.Body == nil {
		return "", false
	}
	var value string
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		cl, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		for _, elt := range cl.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if key, ok := kv.Key.(*ast.Ident); ok && key.Name == field {
				if lit, ok := stringLiteral(kv.Value); ok {
					value = lit
					found = true
					return false
				}
			}
		}
		return true
	})
	return value, found
}

func stringLiteral(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	val, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return val, true
}

func (c *routeCollector) collectFunc(importPath, recvType, funcName, prefix string, depth int) error {
	if depth > 16 {
		return fmt.Errorf("路由注册递归过深: %s.%s", importPath, funcName)
	}
	key := importPath + "|" + recvType + "|" + funcName + "|" + prefix
	if c.stack[key] {
		return fmt.Errorf("检测到路由注册循环: %s", key)
	}
	pi, err := c.loader.loadPackage(importPath)
	if err != nil {
		return err
	}
	var fn *ast.FuncDecl
	if recvType == "" {
		fn = pi.funcs[funcName]
	} else {
		fn = pi.recvs[recvType+"."+funcName]
	}
	if fn == nil || fn.Body == nil {
		return fmt.Errorf("%s: 未找到函数 %s.%s", importPath, recvType, funcName)
	}
	fi := pi.fileFor(fn.Pos())
	if fi == nil {
		return fmt.Errorf("%s: 未找到 %s.%s 所在文件", importPath, recvType, funcName)
	}
	env := routeEnv{groups: map[string]string{}, dynamic: map[string]string{}}
	if fn.Type.Params != nil && len(fn.Type.Params.List) > 0 {
		for _, field := range fn.Type.Params.List {
			for _, name := range field.Names {
				env.groups[name.Name] = prefix
			}
		}
	}
	c.stack[key] = true
	defer delete(c.stack, key)
	ctx := routeCtx{importPath: importPath, recvType: recvType, funcName: funcName, file: fi, prefix: prefix, depth: depth}
	return c.collectStmts(fn.Body.List, &env, ctx)
}

func (c *routeCollector) collectStmts(stmts []ast.Stmt, env *routeEnv, ctx routeCtx) error {
	for _, stmt := range stmts {
		if err := c.collectStmt(stmt, env, ctx); err != nil {
			return err
		}
	}
	return nil
}

func (c *routeCollector) collectStmt(stmt ast.Stmt, env *routeEnv, ctx routeCtx) error {
	switch st := stmt.(type) {
	case *ast.AssignStmt:
		return c.handleAssign(st, env, ctx)
	case *ast.ExprStmt:
		call, ok := st.X.(*ast.CallExpr)
		if !ok {
			return nil
		}
		return c.handleCall(call, env, ctx)
	case *ast.IfStmt:
		if st.Init != nil {
			if err := c.collectStmt(st.Init, env, ctx); err != nil {
				return err
			}
		}
		branch := env.clone()
		if err := c.collectStmts(st.Body.List, &branch, ctx); err != nil {
			return err
		}
		if st.Else != nil {
			other := env.clone()
			if err := c.collectStmt(st.Else, &other, ctx); err != nil {
				return err
			}
		}
		return nil
	case *ast.RangeStmt:
		bodyEnv := env.clone()
		if isProvidersSelector(st.X) {
			if id, ok := st.Key.(*ast.Ident); ok {
				bodyEnv.dynamic[id.Name] = "{provider}"
			}
			if id, ok := st.Value.(*ast.Ident); ok {
				bodyEnv.dynamic[id.Name] = "{provider}"
			}
		}
		return c.collectStmts(st.Body.List, &bodyEnv, ctx)
	case *ast.ForStmt:
		bodyEnv := env.clone()
		if st.Init != nil {
			if err := c.collectStmt(st.Init, &bodyEnv, ctx); err != nil {
				return err
			}
		}
		return c.collectStmts(st.Body.List, &bodyEnv, ctx)
	case *ast.BlockStmt:
		blockEnv := env.clone()
		return c.collectStmts(st.List, &blockEnv, ctx)
	case *ast.LabeledStmt:
		return c.collectStmt(st.Stmt, env, ctx)
	case *ast.SwitchStmt:
		switchEnv := env.clone()
		if st.Init != nil {
			if err := c.collectStmt(st.Init, &switchEnv, ctx); err != nil {
				return err
			}
		}
		for _, item := range st.Body.List {
			cc, ok := item.(*ast.CaseClause)
			if !ok {
				continue
			}
			caseEnv := switchEnv.clone()
			if err := c.collectStmts(cc.Body, &caseEnv, ctx); err != nil {
				return err
			}
		}
		return nil
	case *ast.TypeSwitchStmt:
		switchEnv := env.clone()
		if st.Init != nil {
			if err := c.collectStmt(st.Init, &switchEnv, ctx); err != nil {
				return err
			}
		}
		for _, item := range st.Body.List {
			cc, ok := item.(*ast.CaseClause)
			if !ok {
				continue
			}
			caseEnv := switchEnv.clone()
			if err := c.collectStmts(cc.Body, &caseEnv, ctx); err != nil {
				return err
			}
		}
		return nil
	}
	return nil
}

func isProvidersSelector(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "providers"
}

func (c *routeCollector) handleAssign(st *ast.AssignStmt, env *routeEnv, ctx routeCtx) error {
	for i, rhs := range st.Rhs {
		if i >= len(st.Lhs) {
			break
		}
		lhs, ok := st.Lhs[i].(*ast.Ident)
		if !ok {
			continue
		}
		if call, ok := rhs.(*ast.CallExpr); ok {
			if prefix, ok, err := c.groupPrefixMaybe(call, env); err != nil {
				return err
			} else if ok {
				env.groups[lhs.Name] = prefix
				continue
			}
		}
		if id, ok := rhs.(*ast.Ident); ok {
			if prefix, exists := env.groups[id.Name]; exists {
				env.groups[lhs.Name] = prefix
				continue
			}
			if dyn, exists := env.dynamic[id.Name]; exists {
				env.dynamic[lhs.Name] = dyn
				continue
			}
		}
	}
	return nil
}

// groupPrefixMaybe 解析 x := y.Group("/path") 形式的调用。
func (c *routeCollector) groupPrefixMaybe(call *ast.CallExpr, env *routeEnv) (string, bool, error) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Group" {
		return "", false, nil
	}
	recv, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false, nil
	}
	base, exists := env.groups[recv.Name]
	if !exists {
		return "", false, fmt.Errorf("无法解析路由 Group 接收变量 %q", recv.Name)
	}
	if len(call.Args) != 1 {
		return "", false, fmt.Errorf("Group 调用参数数量异常")
	}
	lit, ok := stringLiteral(call.Args[0])
	if !ok {
		return "", false, fmt.Errorf("Group 路径不是字符串字面量")
	}
	return joinPath(base, lit), true, nil
}

func (c *routeCollector) handleCall(call *ast.CallExpr, env *routeEnv, ctx routeCtx) error {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	name := sel.Sel.Name
	pos := c.loader.fset.Position(call.Pos())
	relFile, _ := filepath.Rel(c.loader.root, pos.Filename)
	relFile = filepath.ToSlash(relFile)

	if httpMethods[strings.ToUpper(name)] {
		method := strings.ToUpper(name)
		recv, ok := sel.X.(*ast.Ident)
		if !ok {
			return fmt.Errorf("%s:%d: 路由方法 %s 的接收者不是变量", relFile, pos.Line, method)
		}
		base, exists := env.groups[recv.Name]
		if !exists {
			return fmt.Errorf("%s:%d: 无法解析路由组变量 %q", relFile, pos.Line, recv.Name)
		}
		if len(call.Args) < 1 {
			return fmt.Errorf("%s:%d: 路由 %s 缺少 path 参数", relFile, pos.Line, method)
		}
		segment, ok := evalRoutePath(call.Args[0], env.dynamic)
		if !ok {
			return fmt.Errorf("%s:%d: 无法解析路由 path 表达式", relFile, pos.Line)
		}
		full := normalizeRoutePath(joinPath(base, segment))
		if !strings.HasPrefix(full, routePrefix) {
			return fmt.Errorf("%s:%d: 路由 %s 不在 %s 前缀下（实际 %s）", relFile, pos.Line, method, routePrefix, full)
		}
		full = strings.TrimPrefix(full, supportedBasePath)
		if full == "" {
			full = "/"
		}
		key := method + " " + full
		if _, dup := c.routes[key]; dup {
			return fmt.Errorf("%s:%d: 重复注册路由 %s", relFile, pos.Line, key)
		}
		c.routes[key] = Route{Method: method, Path: full, Source: relFile}
		return nil
	}

	if name == "RegisterRoutes" {
		recv, ok := sel.X.(*ast.Ident)
		if !ok {
			return nil
		}
		target, ok := ctx.file.imports[recv.Name]
		if !ok {
			return nil
		}
		if !strings.HasPrefix(target, c.loader.modulePath+"/") {
			return nil
		}
		if len(call.Args) < 1 {
			return fmt.Errorf("%s:%d: %s.RegisterRoutes 缺少路由组参数", relFile, pos.Line, recv.Name)
		}
		targetPrefix, err := resolveGroupArg(call.Args[0], env, relFile, pos.Line)
		if err != nil {
			return err
		}
		return c.collectFunc(target, "", "RegisterRoutes", targetPrefix, ctx.depth+1)
	}
	return nil
}

func resolveGroupArg(expr ast.Expr, env *routeEnv, file string, line int) (string, error) {
	switch e := expr.(type) {
	case *ast.Ident:
		if prefix, ok := env.groups[e.Name]; ok {
			return prefix, nil
		}
		return "", fmt.Errorf("%s:%d: 无法解析路由组变量 %q", file, line, e.Name)
	case *ast.CallExpr:
		sel, ok := e.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Group" {
			return "", fmt.Errorf("%s:%d: 路由组参数不是 Group 调用", file, line)
		}
		recv, ok := sel.X.(*ast.Ident)
		if !ok {
			return "", fmt.Errorf("%s:%d: Group 接收者不是变量", file, line)
		}
		base, ok := env.groups[recv.Name]
		if !ok {
			return "", fmt.Errorf("%s:%d: 无法解析 Group 接收变量 %q", file, line, recv.Name)
		}
		if len(e.Args) != 1 {
			return "", fmt.Errorf("%s:%d: Group 参数数量异常", file, line)
		}
		lit, ok := stringLiteral(e.Args[0])
		if !ok {
			return "", fmt.Errorf("%s:%d: Group 路径不是字符串字面量", file, line)
		}
		return joinPath(base, lit), nil
	}
	return "", fmt.Errorf("%s:%d: 不支持的路由组参数表达式 %T", file, line, expr)
}

func evalRoutePath(expr ast.Expr, dynamic map[string]string) (string, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		return stringLiteral(e)
	case *ast.Ident:
		v, ok := dynamic[e.Name]
		return v, ok
	case *ast.ParenExpr:
		return evalRoutePath(e.X, dynamic)
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		left, ok1 := evalRoutePath(e.X, dynamic)
		right, ok2 := evalRoutePath(e.Y, dynamic)
		if !ok1 || !ok2 {
			return "", false
		}
		return left + right, true
	}
	return "", false
}

func joinPath(prefix, p string) string {
	if p == "" {
		if prefix == "" {
			return "/"
		}
		return prefix
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if prefix == "" {
		return p
	}
	return strings.TrimRight(prefix, "/") + p
}

func normalizeRoutePath(p string) string {
	if p == "" {
		return "/"
	}
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		if len(seg) > 1 && (seg[0] == ':' || seg[0] == '*') {
			segs[i] = "{" + seg[1:] + "}"
		}
	}
	out := strings.Join(segs, "/")
	if !strings.HasPrefix(out, "/") {
		out = "/" + out
	}
	if len(out) > 1 {
		out = strings.TrimRight(out, "/")
	}
	return out
}
