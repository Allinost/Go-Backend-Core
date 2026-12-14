// 资产调度任务检查。用法见 docs/testing/finance-uat/README.md。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var (
	base = flag.String("base", "http://localhost:29090/api/v1", "API 基地址")
	user = flag.String("user", "uat_admin", "管理员账号")
	pass = flag.String("pass", "Test123456", "管理员密码")
	run  = flag.Bool("run", false, "立即触发资产任务并检查日志")
)

var token string
var client = &http.Client{Timeout: 120 * time.Second}

func call(method, path string, body any) (int, map[string]any, []byte) {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, *base+path, rdr)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return -1, nil, []byte(err.Error())
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	env := map[string]any{}
	_ = json.Unmarshal(raw, &env)
	return resp.StatusCode, env, raw
}

func main() {
	flag.Parse()
	st, env, raw := call("POST", "/auth/login", map[string]any{"username": *user, "password": *pass})
	if st != 200 {
		fmt.Println("登录失败:", string(raw))
		os.Exit(1)
	}
	token = env["data"].(map[string]any)["access_token"].(string)

	st, env, raw = call("GET", "/scheduler/tasks", nil)
	if st != 200 {
		fmt.Println("查询任务失败:", string(raw))
		os.Exit(1)
	}
	tasks, _ := env["data"].([]any)
	assetTasks := []map[string]any{}
	for _, it := range tasks {
		m := it.(map[string]any)
		if strings.HasPrefix(fmt.Sprint(m["name"]), "asset_") {
			assetTasks = append(assetTasks, m)
		}
	}
	fmt.Printf("资产任务 %d 个\n", len(assetTasks))
	for _, t := range assetTasks {
		fmt.Printf("- id=%v name=%v status=%v cron=%v\n", t["id"], t["name"], t["status"], t["expression"])
	}
	if len(assetTasks) < 4 {
		fmt.Println("FAIL 资产任务少于 4 个")
		os.Exit(1)
	}

	if *run {
		for _, t := range assetTasks {
			st, env, raw := call("POST", fmt.Sprintf("/scheduler/tasks/%v/run", t["id"]), nil)
			if st != 200 {
				fmt.Printf("FAIL 触发 %v: %s\n", t["name"], string(raw))
				os.Exit(1)
			}
			fmt.Printf("触发 %v: %v\n", t["name"], env["data"])
		}
		fmt.Println("等待任务执行...")
		time.Sleep(8 * time.Second)
		for _, t := range assetTasks {
			st, env, raw := call("GET", fmt.Sprintf("/scheduler/tasks/%v/logs", t["id"]), nil)
			if st != 200 {
				fmt.Printf("FAIL 日志 %v: %s\n", t["name"], string(raw))
				os.Exit(1)
			}
			list, _ := env["data"].([]any)
			if len(list) == 0 {
				fmt.Printf("FAIL %v 无日志\n", t["name"])
				os.Exit(1)
			}
			latest := list[0].(map[string]any)
			fmt.Printf("- %v: status=%v started=%v ended=%v\n", t["name"], latest["status"], latest["started_at"], latest["ended_at"])
			if fmt.Sprint(latest["status"]) != "success" {
				fmt.Printf("FAIL %v 最近执行非 success\n", t["name"])
				os.Exit(1)
			}
		}
	}

	// 暂停/恢复第一项
	first := assetTasks[0]
	call("POST", fmt.Sprintf("/scheduler/tasks/%v/pause", first["id"]), nil)
	_, env, _ = call("GET", "/scheduler/tasks", nil)
	pausedOK := false
	if list, ok := env["data"].([]any); ok {
		for _, it := range list {
			m := it.(map[string]any)
			if fmt.Sprint(m["id"]) == fmt.Sprint(first["id"]) && fmt.Sprint(m["status"]) == "paused" {
				pausedOK = true
			}
		}
	}
	call("POST", fmt.Sprintf("/scheduler/tasks/%v/resume", first["id"]), nil)
	_, env, _ = call("GET", "/scheduler/tasks", nil)
	resumedOK := false
	if list, ok := env["data"].([]any); ok {
		for _, it := range list {
			m := it.(map[string]any)
			if fmt.Sprint(m["id"]) == fmt.Sprint(first["id"]) && fmt.Sprint(m["status"]) == "active" {
				resumedOK = true
			}
		}
	}
	if !pausedOK || !resumedOK {
		fmt.Println("FAIL 暂停/恢复状态异常")
		os.Exit(1)
	}
	fmt.Println("PASS 调度任务注册、执行日志与暂停/恢复")
}
