// Command consistency 提供无需数据库/外部服务的 CI 一致性检查：
//   - routes:  代码实际注册的 API 路由与 api/swagger/swagger.yaml 的 paths + methods 差异检查
//   - actions: 集成动作（action.Definition）数量与名称基线检查
//
// 用法：
//
//	go run ./scripts/ci/consistency routes
//	go run ./scripts/ci/consistency actions
//	go run ./scripts/ci/consistency all
//
// 更新基线（仅在确认为合法变更后手动执行）：
//
//	go run ./scripts/ci/consistency routes --update-baseline
//	go run ./scripts/ci/consistency actions --update-baseline
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

const (
	defaultRouteBaseline  = "scripts/ci/baselines/route-swagger-baseline.json"
	defaultActionBaseline = "scripts/ci/baselines/integration-actions-baseline.json"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "routes":
		return runRoutes(args[1:], stdout, stderr)
	case "actions":
		return runActions(args[1:], stdout, stderr)
	case "all":
		return runAll(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "未知子命令: %s\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `用法:
  go run ./scripts/ci/consistency routes  [--root dir] [--swagger path] [--baseline path] [--update-baseline] [--json]
  go run ./scripts/ci/consistency actions [--root dir] [--baseline path] [--update-baseline] [--json]
  go run ./scripts/ci/consistency all     [--root dir] [--json]

说明:
  routes  检查代码注册路由与 Swagger paths/methods 的差异；未知缺失/多余/方法不匹配会失败。
  actions 统计集成 action.Definition 定义数量与名称，与基线严格对比；超出/低于/改名均失败。
  --update-baseline 仅用于确认变更合法后手动刷新基线文件，CI 不应使用。
`)
}

func runAll(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("all", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", "", "仓库根目录（默认自动向上查找 go.mod）")
	asJSON := fs.Bool("json", false, "以 JSON 输出结果")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	routeArgs := []string{"--root", *root, "--baseline", defaultRouteBaseline}
	actionArgs := []string{"--root", *root, "--baseline", defaultActionBaseline}
	if *asJSON {
		routeArgs = append(routeArgs, "--json")
		actionArgs = append(actionArgs, "--json")
	}
	rc := runRoutes(routeArgs, stdout, stderr)
	ac := runActions(actionArgs, stdout, stderr)
	if rc != 0 {
		return rc
	}
	return ac
}
