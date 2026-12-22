package login3rd

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Allinost/go-backend-core/zzz/login3rd/browser"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func newWSTestServer(t *testing.T, ctx context.Context, session *browser.RemoteSession, exec remoteWSExecutor, cfg remoteWSConfig) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		serveRemoteSessionWS(ctx, conn, session, cfg, exec)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func dialWSTest(t *testing.T, ts *httptest.Server) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("连接测试 WebSocket 失败：%v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func readWSMessage(t *testing.T, conn *websocket.Conn, timeout time.Duration) map[string]any {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatalf("设置读超时失败：%v", err)
	}
	var msg map[string]any
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("读取 WebSocket 消息失败：%v", err)
	}
	return msg
}

func readWSMessageOfType(t *testing.T, conn *websocket.Conn, wantType string, timeout time.Duration) map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("等待 %s 消息超时", wantType)
		}
		msg := readWSMessage(t, conn, remaining)
		if msg["type"] == wantType {
			return msg
		}
	}
}

func setSessionScreen(session *browser.RemoteSession, data []byte) {
	session.ScreenMu.Lock()
	session.LastScreen = data
	session.ScreenMu.Unlock()
}

func finishSession(session *browser.RemoteSession, result *browser.SessionResult) {
	session.ResultMu.Lock()
	session.Result = result
	session.ResultMu.Unlock()
	close(session.Done)
}

func testWSConfig() remoteWSConfig {
	return remoteWSConfig{
		ScreenshotInterval: 20 * time.Millisecond,
		WriteWait:          time.Second,
		PongWait:           2 * time.Second,
		PingPeriod:         time.Second,
	}
}

func TestRemoteSessionWSScreenshotTickerAndSuccess(t *testing.T) {
	session := &browser.RemoteSession{
		Done:   make(chan struct{}),
		Result: &browser.SessionResult{},
	}
	setSessionScreen(session, []byte("screen-1"))

	ts := newWSTestServer(t, context.Background(), session, nil, testWSConfig())
	conn := dialWSTest(t, ts)

	initial := readWSMessageOfType(t, conn, "screenshot", time.Second)
	if initial["data"] != base64.StdEncoding.EncodeToString([]byte("screen-1")) {
		t.Fatalf("初始截图内容异常：%v", initial["data"])
	}

	// 客户端不发送任何消息，服务端仍应按 ticker 推送新截图。
	setSessionScreen(session, []byte("screen-2"))
	updated := readWSMessageOfType(t, conn, "screenshot", time.Second)
	if updated["data"] != base64.StdEncoding.EncodeToString([]byte("screen-2")) {
		t.Fatalf("定时截图内容异常：%v", updated["data"])
	}

	finishSession(session, &browser.SessionResult{Success: true})
	success := readWSMessageOfType(t, conn, "login_success", time.Second)
	if success["message"] != "登录成功！" {
		t.Fatalf("登录成功消息异常：%v", success)
	}

	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("登录完成后服务端应关闭 WebSocket 连接")
	}
}

func TestRemoteSessionWSLoginFailed(t *testing.T) {
	cases := []struct {
		name     string
		result   *browser.SessionResult
		wantText string
	}{
		{"带错误信息", &browser.SessionResult{Success: false, Error: "验证码错误"}, "验证码错误"},
		{"错误信息为空", &browser.SessionResult{Success: false}, "登录失败"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session := &browser.RemoteSession{
				Done:   make(chan struct{}),
				Result: &browser.SessionResult{},
			}
			cfg := testWSConfig()
			cfg.ScreenshotInterval = time.Second
			ts := newWSTestServer(t, context.Background(), session, nil, cfg)
			conn := dialWSTest(t, ts)

			finishSession(session, tc.result)
			failed := readWSMessageOfType(t, conn, "login_failed", time.Second)
			if failed["error"] != tc.wantText {
				t.Fatalf("登录失败消息异常：%v，期望 %q", failed["error"], tc.wantText)
			}
		})
	}
}

func TestRemoteSessionWSCommandsAndClose(t *testing.T) {
	session := &browser.RemoteSession{
		Done:   make(chan struct{}),
		Result: &browser.SessionResult{},
	}
	received := make(chan remoteWSCommand, 4)
	exec := func(_ *browser.RemoteSession, cmd remoteWSCommand) {
		received <- cmd
	}
	cfg := testWSConfig()
	cfg.ScreenshotInterval = time.Second
	ts := newWSTestServer(t, context.Background(), session, exec, cfg)
	conn := dialWSTest(t, ts)

	if err := conn.WriteJSON(map[string]string{"type": "input", "selector": "#username", "value": "alice"}); err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteJSON(map[string]string{"type": "click", "selector": "#submit"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []remoteWSCommand{
		{Type: "input", Selector: "#username", Value: "alice"},
		{Type: "click", Selector: "#submit"},
	} {
		select {
		case got := <-received:
			if got != want {
				t.Fatalf("指令分发异常：%+v，期望 %+v", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("等待指令 %+v 超时", want)
		}
	}

	if err := conn.WriteJSON(map[string]string{"type": "close"}); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("收到 close 指令后服务端应关闭 WebSocket 连接")
	}
}

func TestRemoteSessionWSRequestContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	session := &browser.RemoteSession{
		Done:   make(chan struct{}),
		Result: &browser.SessionResult{},
	}
	cfg := testWSConfig()
	cfg.ScreenshotInterval = time.Second
	ts := newWSTestServer(t, ctx, session, nil, cfg)
	conn := dialWSTest(t, ts)

	cancel()
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("请求上下文取消后服务端应关闭 WebSocket 连接")
	}
}

func TestRemoteSessionWSUnknownToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &Service{remoteMgr: browser.NewRemoteManager("")}
	h := NewHandler(svc)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/remote/session/missing/ws", nil)
	c.Params = gin.Params{{Key: "token", Value: "missing"}}
	h.RemoteSessionWS(c)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("未知 token 应返回 404，实际 %d：%s", rec.Code, rec.Body.String())
	}
}
