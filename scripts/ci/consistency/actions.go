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
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	actionBaselineSchema = 1
	integrationActionPkg = "internal/services/action"
)

// actionBaseline 集成动作总数与名称基线。默认严格比对数量与完整集合。
type actionBaseline struct {
	SchemaVersion int      `json:"schema_version"`
	Description   string   `json:"description"`
	Count         int      `json:"count"`
	Actions       []string `json:"actions"`
}

type actionCheckResult struct {
	Count                   int      `json:"count"`
	BaselineCount           int      `json:"baseline_count"`
	Delta                   int      `json:"delta"`
	Added                   []string `json:"added"`
	Removed                 []string `json:"removed"`
	IncludesIntegrationPing bool     `json:"includes_integration_ping"`
	OK                      bool     `json:"ok"`
	BaselineUpdated         bool     `json:"baseline_updated,omitempty"`
	BaselinePath            string   `json:"baseline_path"`
}

type actionInfo struct {
	Name   string
	Source string
}

func runActions(args []string, stdout, stderr io.Writer) int {
	fsFlag := flag.NewFlagSet("actions", flag.ContinueOnError)
	fsFlag.SetOutput(stderr)
	rootFlag := fsFlag.String("root", "", "仓库根目录（默认自动向上查找 go.mod）")
	baselineFlag := fsFlag.String("baseline", defaultActionBaseline, "动作基线 JSON 路径（相对仓库根目录）")
	update := fsFlag.Bool("update-baseline", false, "按当前动作列表重新生成基线文件")
	asJSON := fsFlag.Bool("json", false, "以 JSON 输出结果")
	if err := fsFlag.Parse(args); err != nil {
		return 2
	}

	root, err := resolveRoot(*rootFlag)
	if err != nil {
		fmt.Fprintln(stderr, "错误:", err)
		return 1
	}
	baselinePath := resolvePath(root, *baselineFlag)

	actions, err := scanIntegrationActions(root)
	if err != nil {
		fmt.Fprintln(stderr, "扫描集成动作失败:", err)
		return 1
	}
	res := actionCheckResult{
		Count:        len(actions),
		Added:        []string{},
		Removed:      []string{},
		BaselinePath: displayPath(root, baselinePath),
	}
	for _, a := range actions {
		if a.Name == "integration.ping" {
			res.IncludesIntegrationPing = true
			break
		}
	}

	var baseline actionBaseline
	baselineExists := true
	if data, readErr := os.ReadFile(baselinePath); readErr == nil {
		if err := json.Unmarshal(data, &baseline); err != nil {
			fmt.Fprintf(stderr, "解析动作基线 %s 失败: %v\n", baselinePath, err)
			return 1
		}
		if baseline.SchemaVersion != actionBaselineSchema {
			fmt.Fprintf(stderr, "动作基线 schema_version=%d，期望 %d\n", baseline.SchemaVersion, actionBaselineSchema)
			return 1
		}
		if baseline.Count != len(baseline.Actions) {
			fmt.Fprintf(stderr, "动作基线损坏: count=%d 但 actions 数量=%d\n", baseline.Count, len(baseline.Actions))
			return 1
		}
	} else if errors.Is(readErr, os.ErrNotExist) {
		baselineExists = false
	} else {
		fmt.Fprintf(stderr, "读取动作基线 %s 失败: %v\n", baselinePath, readErr)
		return 1
	}

	if *update {
		names := make([]string, 0, len(actions))
		for _, a := range actions {
			names = append(names, a.Name)
		}
		sort.Strings(names)
		newBaseline := actionBaseline{
			SchemaVersion: actionBaselineSchema,
			Description:   "集成动作总数基线（静态收集 action.Definition 声明，包含 integration.ping 内置动作与各模块 RegisterActions 注册动作；145 基线含 Goodser 模块）。新增/删除/改名动作需确认后显式更新基线。",
			Count:         len(names),
			Actions:       names,
		}
		if err := writeJSONFile(baselinePath, newBaseline); err != nil {
			fmt.Fprintln(stderr, "写入动作基线失败:", err)
			return 1
		}
		baseline = newBaseline
		baselineExists = true
		res.BaselineUpdated = true
	}

	if !baselineExists {
		fmt.Fprintf(stderr, "错误: 动作基线文件不存在: %s（确认后可用 --update-baseline 生成）\n", baselinePath)
		return 1
	}

	baseSet := map[string]bool{}
	for _, name := range baseline.Actions {
		baseSet[name] = true
	}
	currentSet := map[string]bool{}
	for _, a := range actions {
		currentSet[a.Name] = true
	}
	for name := range currentSet {
		if !baseSet[name] {
			res.Added = append(res.Added, name)
		}
	}
	for name := range baseSet {
		if !currentSet[name] {
			res.Removed = append(res.Removed, name)
		}
	}
	sort.Strings(res.Added)
	sort.Strings(res.Removed)
	res.BaselineCount = baseline.Count
	res.Delta = res.Count - baseline.Count
	res.OK = res.Count == baseline.Count && len(res.Added) == 0 && len(res.Removed) == 0

	if *asJSON {
		if err := writeJSON(stdout, res); err != nil {
			fmt.Fprintln(stderr, "输出 JSON 失败:", err)
			return 1
		}
	} else {
		printActionResult(stdout, res)
	}
	if !res.OK {
		return 1
	}
	return 0
}

func printActionResult(w io.Writer, res actionCheckResult) {
	fmt.Fprintln(w, "==> 集成动作总数基线检查")
	fmt.Fprintf(w, "  当前动作数: %d（含 integration.ping: %v）\n", res.Count, res.IncludesIntegrationPing)
	fmt.Fprintf(w, "  基线动作数: %d\n", res.BaselineCount)
	fmt.Fprintf(w, "  数量差异: %+d（新增 %d，移除 %d）\n", res.Delta, len(res.Added), len(res.Removed))
	if res.BaselineUpdated {
		fmt.Fprintln(w, "  基线已更新。")
	}
	if len(res.Added) > 0 {
		fmt.Fprintln(w, "  新增动作（不在基线中）:")
		for _, name := range res.Added {
			fmt.Fprintf(w, "    + %s\n", name)
		}
	}
	if len(res.Removed) > 0 {
		fmt.Fprintln(w, "  基线中存在但当前未找到:")
		for _, name := range res.Removed {
			fmt.Fprintf(w, "    - %s\n", name)
		}
	}
	if res.OK {
		fmt.Fprintln(w, "  OK")
	} else {
		fmt.Fprintln(w, "  FAILED；确认变更合法后执行: go run ./scripts/ci/consistency actions --update-baseline")
	}
}

// scanIntegrationActions 通过 AST 收集 internal / zzz / cmd 下非测试代码中的所有
// action.Definition Name 字面量。不执行任何 Init，不依赖 DB/Redis/RustFS。
func scanIntegrationActions(root string) ([]actionInfo, error) {
	modulePath, err := readModulePath(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	actionImport := modulePath + "/" + integrationActionPkg
	fset := token.NewFileSet()
	seen := map[string]string{}
	var list []actionInfo

	for _, base := range []string{"internal", "zzz", "cmd"} {
		baseDir := filepath.Join(root, base)
		if _, err := os.Stat(baseDir); err != nil {
			continue
		}
		err := filepath.WalkDir(baseDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "testdata" || strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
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
				imports[alias] = p
			}
			actionAliases := map[string]bool{}
			for alias, impPath := range imports {
				if impPath == actionImport {
					actionAliases[alias] = true
				}
			}
			if len(actionAliases) == 0 {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			var inspectErr error
			processDefinition := func(cl *ast.CompositeLit, allowZero bool) bool {
				// 忽略零值字面量（例如 action.Definition{} 作为零值返回），它不代表注册动作。
				if len(cl.Elts) == 0 {
					if allowZero {
						return true
					}
					inspectErr = fmt.Errorf("%s:%d: action.Definition 为空字面量", rel, fset.Position(cl.Pos()).Line)
					return false
				}
				found := false
				for _, elt := range cl.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := kv.Key.(*ast.Ident)
					if !ok || key.Name != "Name" {
						continue
					}
					lit, ok := kv.Value.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						inspectErr = fmt.Errorf("%s:%d: action.Definition.Name 不是字符串字面量", rel, fset.Position(kv.Value.Pos()).Line)
						return false
					}
					name, err := strconv.Unquote(lit.Value)
					if err != nil {
						inspectErr = fmt.Errorf("%s:%d: action.Definition.Name 解析失败: %w", rel, fset.Position(kv.Value.Pos()).Line, err)
						return false
					}
					name = strings.TrimSpace(name)
					if name == "" {
						inspectErr = fmt.Errorf("%s:%d: action.Definition.Name 为空", rel, fset.Position(kv.Value.Pos()).Line)
						return false
					}
					if prev, exists := seen[name]; exists {
						inspectErr = fmt.Errorf("%s 与 %s 重复声明集成动作 %q", prev, rel, name)
						return false
					}
					seen[name] = rel
					list = append(list, actionInfo{Name: name, Source: rel})
					found = true
					break
				}
				if !found {
					inspectErr = fmt.Errorf("%s:%d: action.Definition 缺少 Name 字段", rel, fset.Position(cl.Pos()).Line)
					return false
				}
				return true
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if inspectErr != nil {
					return false
				}
				cl, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				switch typ := cl.Type.(type) {
				case *ast.SelectorExpr:
					if id, ok := typ.X.(*ast.Ident); ok && actionAliases[id.Name] && typ.Sel.Name == "Definition" {
						return processDefinition(cl, true)
					}
				case *ast.ArrayType:
					if isActionDefinitionType(typ.Elt, actionAliases) {
						for _, elt := range cl.Elts {
							inner, ok := elt.(*ast.CompositeLit)
							if !ok {
								inspectErr = fmt.Errorf("%s:%d: action.Definition 切片元素不是结构体字面量", rel, fset.Position(elt.Pos()).Line)
								return false
							}
							if !processDefinition(inner, false) {
								return false
							}
						}
						return false
					}
				}
				return true
			})
			return inspectErr
		})
		if err != nil {
			return nil, err
		}
	}
	if len(list) == 0 {
		return nil, errors.New("未收集到任何 action.Definition")
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

func isActionDefinitionType(expr ast.Expr, actionAliases map[string]bool) bool {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return isActionDefinitionType(e.X, actionAliases)
	case *ast.SelectorExpr:
		id, ok := e.X.(*ast.Ident)
		return ok && actionAliases[id.Name] && e.Sel.Name == "Definition"
	}
	return false
}
