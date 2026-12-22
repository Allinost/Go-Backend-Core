package login3rd

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/Allinost/go-backend-core/zzz/login3rd/browser"
	"github.com/chromedp/chromedp"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	remoteWSScreenshotInterval = 2 * time.Second
	remoteWSWriteWait          = 10 * time.Second
	remoteWSPongWait           = 60 * time.Second
	remoteWSPingPeriod         = 30 * time.Second
	remoteWSMaxMessageSize     = 4096
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Handler HTTP API 处理器
type Handler struct {
	svc *Service
}

// NewHandler 创建 Handler
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// ---------- 平台 ----------

// ListPlatforms 列出所有支持的第三方平台
// @Summary      列出所有支持的第三方平台
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response{data=[]Platform}
// @Router       /login3rd/platforms [get]
func (h *Handler) ListPlatforms(c *gin.Context) {
	platforms, err := h.svc.ListPlatforms(c.Request.Context())
	if err != nil {
		h.handleError(c, err)
		return
	}
	if platforms == nil {
		platforms = []Platform{}
	}
	response.Success(c, platforms)
}

// ---------- 账号 CRUD ----------

// CreateAccount 新增第三方账号
// @Summary      新增第三方账号
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        body  body  CreateAccountReq  true  "账号信息"
// @Success      200  {object}  response.Response{data=Account}
// @Router       /login3rd/accounts [post]
func (h *Handler) CreateAccount(c *gin.Context) {
	var req CreateAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	account, err := h.svc.CreateAccount(c.Request.Context(), &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, account)
}

// ListAccounts 获取第三方账号列表
// @Summary      获取第三方账号列表
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        page        query  int     false  "页码，默认 1"
// @Param        page_size   query  int     false  "每页数量，默认 20，最大 100"
// @Param        platform_id query  string  false  "筛选平台：jd / taobao / pdd"
// @Param        status      query  string  false  "筛选状态：active / expired / disabled"
// @Param        keyword     query  string  false  "搜索关键词（标签/用户名）"
// @Success      200  {object}  response.Response{data=PaginatedResp[Account]}
// @Router       /login3rd/accounts [get]
func (h *Handler) ListAccounts(c *gin.Context) {
	var req ListAccountsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误")
		return
	}
	req.Normalize()
	items, hasMore, total, err := h.svc.ListAccounts(c.Request.Context(), &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	if items == nil {
		items = []Account{}
	}
	response.Success(c, PaginatedResp[Account]{Items: items, HasMore: hasMore, Total: total})
}

// GetAccount 获取第三方账号详情
// @Summary      获取第三方账号详情
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "账号 ID"
// @Success      200  {object}  response.Response{data=Account}
// @Router       /login3rd/accounts/{id} [get]
func (h *Handler) GetAccount(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	account, err := h.svc.GetAccount(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, account)
}

// UpdateAccount 更新第三方账号
// @Summary      更新第三方账号
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id    path  int              true  "账号 ID"
// @Param        body  body  UpdateAccountReq  true  "更新字段"
// @Success      200  {object}  response.Response{data=Account}
// @Router       /login3rd/accounts/{id} [put]
func (h *Handler) UpdateAccount(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	var req UpdateAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	account, err := h.svc.UpdateAccount(c.Request.Context(), id, &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, account)
}

// DeleteAccount 删除第三方账号
// @Summary      删除第三方账号
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "账号 ID"
// @Success      200  {object}  response.Response
// @Router       /login3rd/accounts/{id} [delete]
func (h *Handler) DeleteAccount(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	if err := h.svc.DeleteAccount(c.Request.Context(), id); err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 登录操作 ----------

// AutoLogin 自动登录（使用保存的账号密码）
// @Summary      自动登录（使用保存的账号密码）
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "账号 ID"
// @Success      200  {object}  response.Response{data=Account}
// @Router       /login3rd/accounts/{id}/login [post]
func (h *Handler) AutoLogin(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	account, err := h.svc.AutoLogin(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, account)
}

// CreateRemoteSession 创建远程浏览器登录会话
// @Summary      创建远程浏览器登录会话（返回链接，供 webhook 使用）
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "账号 ID"
// @Success      200  {object}  response.Response{data=object{token=string,url=string,ws_url=string,is_local=bool}}
// @Router       /login3rd/accounts/{id}/remote-login [post]
func (h *Handler) CreateRemoteSession(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	token, err := h.svc.CreateRemoteSession(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	// 优先使用浏览器 Origin，确保通过 Vite/Nginx 代理访问时返回的登录页和 WS 地址
	// 仍然是前端同源地址，而不是后端内网 Host（否则 iMac 等客户端会连到自己的 localhost）。
	baseURL := strings.TrimRight(c.GetHeader("Origin"), "/")
	if baseURL == "" {
		scheme := "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
		baseURL = scheme + "://" + c.Request.Host
	}
	remoteURL := baseURL + "/api/v1/login3rd/remote/session/" + token

	isLocal := false
	if session, err := h.svc.GetRemoteManager().GetSession(token); err == nil && session != nil {
		isLocal = session.IsLocal
	}
	resp := gin.H{
		"token":    token,
		"url":      remoteURL,
		"ws_url":   remoteURL + "/ws",
		"is_local": isLocal,
	}
	response.Success(c, resp)
}

// GetAccountStatus 获取账号登录状态
// @Summary      获取账号登录状态
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "账号 ID"
// @Success      200  {object}  response.Response{data=AccountStatusResp}
// @Router       /login3rd/accounts/{id}/status [get]
func (h *Handler) GetAccountStatus(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	status, err := h.svc.GetAccountStatus(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, status)
}

// RefreshSession 刷新登录会话
// @Summary      刷新登录会话（尝试用 refresh token 续期）
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "账号 ID"
// @Success      200  {object}  response.Response{data=Account}
// @Router       /login3rd/accounts/{id}/refresh [post]
func (h *Handler) RefreshSession(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	account, err := h.svc.RefreshSession(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, account)
}

// VerifySession 验证登录会话
// @Summary      验证登录会话是否有效
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "账号 ID"
// @Success      200  {object}  response.Response{data=object{valid=bool}}
// @Router       /login3rd/accounts/{id}/verify [post]
func (h *Handler) VerifySession(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	valid, err := h.svc.VerifySession(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, gin.H{"valid": valid})
}

// Logout 登出（清除 session 数据）
// @Summary      登出（清除 session 数据）
// @Tags         login3rd
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "账号 ID"
// @Success      200  {object}  response.Response
// @Router       /login3rd/accounts/{id}/logout [post]
func (h *Handler) Logout(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效的账号 ID")
		return
	}
	if err := h.svc.Logout(c.Request.Context(), id); err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 远程浏览器 ----------

// RemoteSessionPage 远程浏览器页面
// @Summary      远程浏览器页面（Web 前端）
// @Tags         login3rd
// @Produce      html
// @Param        token   path  string  true  "会话 token"
// @Router       /login3rd/remote/session/{token} [get]
func (h *Handler) RemoteSessionPage(c *gin.Context) {
	token := c.Param("token")
	session, err := h.svc.GetRemoteManager().GetSession(token)
	if err != nil {
		response.Fail(c, appErr.New(appErr.CodeNotFound, "会话不存在或已过期"))
		return
	}
	var html string
	if session.IsLocal {
		html = buildLocalHTML(token)
	} else {
		html = buildRemoteHTML(token)
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}

// RemoteSessionStatus 获取远程会话状态（用于本地模式轮询）
// @Summary      获取远程会话状态
// @Tags         login3rd
// @Param        token   path  string  true  "会话 token"
// @Router       /login3rd/remote/session/{token}/status [get]
func (h *Handler) RemoteSessionStatus(c *gin.Context) {
	token := c.Param("token")
	session, err := h.svc.GetRemoteManager().GetSession(token)
	if err != nil {
		response.Fail(c, appErr.New(appErr.CodeNotFound, "会话不存在或已过期"))
		return
	}

	done := false
	success := false
	errMsg := ""
	select {
	case <-session.Done:
		done = true
		if result := remoteSessionResultSnapshot(session); result != nil {
			success = result.Success
			errMsg = result.Error
		}
	default:
	}

	response.Success(c, gin.H{
		"done":    done,
		"success": success,
		"error":   errMsg,
	})
}

// RemoteSessionWS 远程浏览器 WebSocket 连接
// @Summary      远程浏览器 WebSocket 连接（推送截图 + 接收指令）
// @Tags         login3rd
// @Param        token   path  string  true  "会话 token"
// @Router       /login3rd/remote/session/{token}/ws [get]
func (h *Handler) RemoteSessionWS(c *gin.Context) {
	token := c.Param("token")
	session, err := h.svc.GetRemoteManager().GetSession(token)
	if err != nil {
		response.Fail(c, appErr.New(appErr.CodeNotFound, "会话不存在或已过期"))
		return
	}

	if session.IsLocal {
		response.Fail(c, appErr.New(appErr.CodeSystemErr, "本地模式不支持 WebSocket"))
		return
	}

	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.Error().Err(err).Msg("升级 WebSocket 失败")
		return
	}

	serveRemoteSessionWS(c.Request.Context(), conn, session, remoteWSConfig{
		ScreenshotInterval: remoteWSScreenshotInterval,
		WriteWait:          remoteWSWriteWait,
		PongWait:           remoteWSPongWait,
		PingPeriod:         remoteWSPingPeriod,
	}, runRemoteWSCommand)
}

type remoteWSConfig struct {
	ScreenshotInterval time.Duration
	WriteWait          time.Duration
	PongWait           time.Duration
	PingPeriod         time.Duration
}

type remoteWSCommand struct {
	Type     string `json:"type"`
	Selector string `json:"selector,omitempty"`
	Value    string `json:"value,omitempty"`
}

type remoteWSExecutor func(session *browser.RemoteSession, cmd remoteWSCommand)

// remoteWSWriter 串行化 WebSocket 写操作，避免截图、结果通知与心跳并发写帧。
type remoteWSWriter struct {
	mu        sync.Mutex
	conn      *websocket.Conn
	writeWait time.Duration
}

func (w *remoteWSWriter) writeJSON(payload any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.conn.SetWriteDeadline(time.Now().Add(w.writeWait)); err != nil {
		return err
	}
	return w.conn.WriteJSON(payload)
}

func (w *remoteWSWriter) writePing() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(w.writeWait))
}

// remoteSessionResultSnapshot 读取会话结果快照（MarkDone 在关闭 Done 前写入 Result）。
func remoteSessionResultSnapshot(session *browser.RemoteSession) *browser.SessionResult {
	if session == nil {
		return nil
	}
	session.ResultMu.Lock()
	defer session.ResultMu.Unlock()
	if session.Result == nil {
		return nil
	}
	result := *session.Result
	return &result
}

// startRemoteWSReader 独立 goroutine 读取客户端指令，避免阻塞截图推送与完成通知。
func startRemoteWSReader(ctx context.Context, conn *websocket.Conn, pongWait time.Duration) <-chan remoteWSCommand {
	commands := make(chan remoteWSCommand, 16)
	conn.SetReadLimit(remoteWSMaxMessageSize)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	go func() {
		defer close(commands)
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(pongWait))
			var cmd remoteWSCommand
			if json.Unmarshal(msg, &cmd) != nil {
				continue
			}
			select {
			case commands <- cmd:
			case <-ctx.Done():
				return
			default:
				// 主循环暂时忙碌时丢弃积压指令，保证读 goroutine 能及时响应关闭。
			}
		}
	}()
	return commands
}

func runRemoteWSCommand(session *browser.RemoteSession, cmd remoteWSCommand) {
	if session == nil || session.BrowserCtx == nil {
		return
	}
	switch cmd.Type {
	case "input":
		if cmd.Selector != "" {
			_ = chromedp.Run(session.BrowserCtx,
				chromedp.SendKeys(cmd.Selector, cmd.Value, chromedp.ByQuery),
			)
		}
	case "click":
		if cmd.Selector != "" {
			_ = chromedp.Run(session.BrowserCtx,
				chromedp.Click(cmd.Selector, chromedp.ByQuery),
			)
		}
	}
}

// serveRemoteSessionWS 运行远程登录 WebSocket 主循环：
// 每 ScreenshotInterval 推送截图，监听 session.Done 推送登录结果，监听客户端指令与请求上下文退出。
func serveRemoteSessionWS(ctx context.Context, conn *websocket.Conn, session *browser.RemoteSession, cfg remoteWSConfig, exec remoteWSExecutor) {
	defer conn.Close()
	if session == nil {
		return
	}
	writer := &remoteWSWriter{conn: conn, writeWait: cfg.WriteWait}

	// 发送初始截图
	if screen := session.GetScreenshotBase64(); screen != "" {
		if err := writer.writeJSON(gin.H{"type": "screenshot", "data": screen}); err != nil {
			return
		}
	}

	commands := startRemoteWSReader(ctx, conn, cfg.PongWait)
	shotTicker := time.NewTicker(cfg.ScreenshotInterval)
	defer shotTicker.Stop()
	pingTicker := time.NewTicker(cfg.PingPeriod)
	defer pingTicker.Stop()

	var browserDone <-chan struct{}
	if session.BrowserCtx != nil {
		browserDone = session.BrowserCtx.Done()
	}

	sendResult := func() {
		result := remoteSessionResultSnapshot(session)
		if result != nil && result.Success {
			_ = writer.writeJSON(gin.H{"type": "login_success", "message": "登录成功！"})
			return
		}
		errMsg := "登录失败"
		if result != nil && strings.TrimSpace(result.Error) != "" {
			errMsg = result.Error
		}
		_ = writer.writeJSON(gin.H{"type": "login_failed", "error": errMsg})
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-browserDone:
			return
		case <-session.Done:
			sendResult()
			return
		case cmd, ok := <-commands:
			if !ok {
				return
			}
			switch cmd.Type {
			case "input", "click":
				if cmd.Selector != "" && exec != nil {
					exec(session, cmd)
				}
			case "close":
				return
			}
		case <-shotTicker.C:
			if screen := session.GetScreenshotBase64(); screen != "" {
				if err := writer.writeJSON(gin.H{"type": "screenshot", "data": screen}); err != nil {
					return
				}
			}
		case <-pingTicker.C:
			if err := writer.writePing(); err != nil {
				return
			}
		}
	}
}

// ---------- 错误处理 ----------

// login3rdHTTPStatus 将 login3rd 业务码映射为 HTTP 状态码（该模块码段 1001-1015 与通用码存在重叠，不能走通用映射）。
func login3rdHTTPStatus(code int) int {
	switch code {
	case ErrCodePlatformNotFound, ErrCodeAccountNotFound, ErrCodeRemoteSessionNotFound, ErrCodeRemoteSessionExpired:
		return 404
	case ErrCodeAccountDisabled:
		return 403
	case ErrCodeSessionExpired:
		return 401
	case ErrCodeAutoLoginNotSupported, ErrCodeInvalidParams:
		return 400
	case ErrCodeAutoLoginFailed, ErrCodeBrowserLoginFailed, ErrCodeSessionVerifyFailed,
		ErrCodeRemoteSessionCreateFailed, ErrCodeWebhookSendFailed:
		return 502
	default:
		return 500
	}
}

func (h *Handler) handleError(c *gin.Context, err error) {
	var lErr *Login3rdError
	if errors.As(err, &lErr) {
		logger.Error().Err(err).Int("login3rd_code", lErr.Code).Msg("login3rd 业务错误")
		c.AbortWithStatusJSON(login3rdHTTPStatus(lErr.Code), response.Response{
			Code: lErr.Code, Message: lErr.Message,
		})
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(c, appErr.New(appErr.CodeNotFound, "资源不存在"))
		return
	}
	logger.Error().Err(err).Msg("login3rd 服务内部错误")
	response.Fail(c, appErr.New(appErr.CodeSystemErr, "服务内部错误"))
}

// buildRemoteHTML 构建远程浏览器页面 HTML
func buildRemoteHTML(token string) string {
	html := `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>远程浏览器登录 - Login3rd</title>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:#1a1a2e;color:#eee;display:flex;justify-content:center;min-height:100vh;padding:20px}
.container{max-width:800px;width:100%}
h1{font-size:20px;margin-bottom:16px;color:#e94560}
.status-bar{background:#16213e;border-radius:8px;padding:12px 16px;margin-bottom:16px;font-size:14px;display:flex;align-items:center;gap:8px}
.status-bar .dot{width:8px;height:8px;border-radius:50%;background:#0f3460;display:inline-block}
.status-bar .dot.connected{background:#00ff88}
.status-bar .dot.error{background:#e94560}
.screenshot-container{background:#16213e;border-radius:8px;overflow:hidden;margin-bottom:16px}
.screenshot-container img{width:100%;display:block}
.controls{background:#16213e;border-radius:8px;padding:16px}
.controls h3{font-size:14px;margin-bottom:12px;color:#aaa}
.input-group{display:flex;gap:8px;margin-bottom:8px}
.input-group input{flex:1;padding:10px 12px;border:1px solid #333;border-radius:6px;background:#0f3460;color:#eee;font-size:14px;outline:none}
.input-group input:focus{border-color:#e94560}
.input-group button{padding:10px 20px;border:none;border-radius:6px;background:#e94560;color:#fff;font-size:14px;cursor:pointer;white-space:nowrap}
.input-group button:hover{background:#c73650}
.input-group button.secondary{background:#0f3460}
.input-group button.secondary:hover{background:#1a4a7a}
.login-overlay{position:fixed;inset:0;background:rgba(0,0,0,0.8);display:flex;align-items:center;justify-content:center;z-index:100}
.login-overlay .box{background:#16213e;border-radius:12px;padding:40px;text-align:center;max-width:400px}
.login-overlay .box .icon{font-size:48px;margin-bottom:16px}
.login-overlay .box h2{font-size:24px;margin-bottom:8px}
.login-overlay .box p{color:#aaa;font-size:14px}
.hidden{display:none}
</style>
</head>
<body>
<div class="container">
<h1>🔑 远程浏览器登录</h1>
<div class="status-bar"><span class="dot" id="statusDot"></span><span id="statusText">正在连接...</span></div>
<div class="screenshot-container"><img id="screenshot" src="" alt="浏览器截图"></div>
<div class="controls">
<h3>操作面板</h3>
<div class="input-group"><input type="text" id="selectorInput" placeholder="CSS 选择器，如 #username"><input type="text" id="valueInput" placeholder="输入内容"><button onclick="sendInput()">发送</button></div>
<div class="input-group"><button class="secondary" onclick="sendClick('#captcha_img')">点击验证码</button><button class="secondary" onclick="sendClick('#loginBtn')">点击登录按钮</button></div>
</div>
</div>
<div id="loginOverlay" class="login-overlay hidden"><div class="box"><div class="icon" id="resultIcon">✅</div><h2 id="resultTitle">登录成功</h2><p id="resultMessage">Cookie 已保存到数据库，你可关闭此页面。</p></div></div>
<script>
var token=` + "`" + token + "`" + `;
var wsProto=location.protocol==='https:'?'wss:':'ws:';
var wsURL=wsProto+'//'+location.host+'/api/v1/login3rd/remote/session/'+token+'/ws';
var ws=null,connected=false;
function connect(){ws=new WebSocket(wsURL);ws.onopen=function(){connected=true;document.getElementById('statusDot').className='dot connected';document.getElementById('statusText').textContent='已连接，等待浏览器加载...'};ws.onmessage=function(e){try{var msg=JSON.parse(e.data);switch(msg.type){case'screenshot':document.getElementById('screenshot').src='data:image/png;base64,'+msg.data;document.getElementById('statusText').textContent='浏览器已加载';break;case'login_success':showResult(true,'登录成功','Cookie 已保存到数据库，你可关闭此页面。');break;case'login_failed':showResult(false,'登录失败',msg.error||'请重试');break}}catch(ex){}};ws.onclose=function(){connected=false;document.getElementById('statusDot').className='dot error';document.getElementById('statusText').textContent='连接已断开';setTimeout(connect,3000)};ws.onerror=function(){document.getElementById('statusDot').className='dot error';document.getElementById('statusText').textContent='连接错误'}}
function sendInput(){var s=document.getElementById('selectorInput').value,v=document.getElementById('valueInput').value;if(!s||!v||!connected)return;ws.send(JSON.stringify({type:'input',selector:s,value:v}));document.getElementById('valueInput').value=''}
function sendClick(s){if(!s||!connected)return;ws.send(JSON.stringify({type:'click',selector:s}))}
function showResult(ok,t,m){document.getElementById('resultIcon').textContent=ok?'✅':'❌';document.getElementById('resultTitle').textContent=t;document.getElementById('resultMessage').textContent=m;document.getElementById('loginOverlay').className='login-overlay';document.getElementById('statusText').textContent=t}
connect();
</script>
</body>
</html>`
	return strings.ReplaceAll(html, "`"+token+"`", token)
}

// buildLocalHTML 本地 Chrome 浏览器页面（简单状态轮询，无需截图/WS）
func buildLocalHTML(token string) string {
	return `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>本地浏览器登录 - Login3rd</title>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:#1a1a2e;color:#eee;display:flex;justify-content:center;min-height:100vh;padding:20px}
.container{max-width:520px;width:100%;text-align:center;margin-top:60px}
h1{font-size:24px;margin-bottom:16px;color:#e94560}
.alert{background:#e94560;color:#fff;border-radius:8px;padding:12px;margin-bottom:16px;font-size:13px}
.status{background:#16213e;border-radius:12px;padding:32px;margin-bottom:16px}
.status .icon{font-size:48px;margin-bottom:16px}
.status p{font-size:14px;color:#aaa;line-height:1.6}
.dot{display:inline-block;width:10px;height:10px;border-radius:50%;background:#00ff88;animation:pulse 1.5s infinite}
@keyframes pulse{0%{opacity:0.3}50%{opacity:1}100%{opacity:0.3}}
.footer{font-size:12px;color:#555}
</style>
</head>
<body>
<div class="container">
<h1>🖥 本地浏览器登录</h1>
<div class="alert">⚠️ 请在<strong>新弹出的 Chrome 窗口</strong>中登录，不要使用原有的 Chrome</div>
<div class="status" id="statusBox">
<div class="icon" id="statusIcon">⏳</div>
<p id="statusText">Chrome 浏览器已打开，请在弹窗中完成登录...</p>
<p style="margin-top:12px"><span class="dot"></span> 等待登录</p>
</div>
<p class="footer">登录成功后 Cookie 将自动保存到数据库</p>
</div>
<script>
var token = "` + token + `";
var baseURL = '/api/v1/login3rd/remote/session/' + token + '/status';
function poll(){fetch(baseURL).then(function(r){return r.json()}).then(function(d){if(d.code!==0)return;var data=d.data;if(data.done){if(data.success){document.getElementById('statusIcon').textContent='✅';document.getElementById('statusText').innerHTML='<strong>登录成功！</strong><br>Cookie 已保存到数据库，你可关闭此页面。';}else{document.getElementById('statusIcon').textContent='❌';document.getElementById('statusText').innerHTML='<strong>登录失败</strong><br>'+(data.error||'请重试');}}else{setTimeout(poll,2000)}}).catch(function(){setTimeout(poll,3000)})}
setTimeout(poll, 1000);
</script>
</body>
</html>`
}
