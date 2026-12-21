package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	"github.com/Allinost/go-backend-core/internal/middleware"
	appErrors "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/Allinost/go-backend-core/internal/services/eventbus"
	"github.com/gin-gonic/gin"
)

type Module struct {
	svc       *auth.Service
	user      auth.UserStore
	blacklist auth.TokenBlacklist
	bus       eventbus.EventBus
	rbac      *auth.RBACService
	providers map[string]auth.SocialProvider
	social    auth.SocialStore
	apiKeys   *auth.ApiKeyService
}

func (m *Module) Name() string {
	return "auth"
}

func (m *Module) Init(cfg *config.Config) error {
	accessExpire, _ := time.ParseDuration(cfg.Auth.JWTExpire)
	if accessExpire <= 0 {
		accessExpire = 30 * time.Minute
	}
	refreshExpire := 7 * 24 * time.Hour

	m.svc = auth.NewService(auth.Config{
		Secret:        cfg.Auth.JWTSecret,
		AccessExpire:  accessExpire,
		RefreshExpire: refreshExpire,
	})

	if database.DB != nil {
		if pool, ok := database.DB.Postgres["main"]; ok && pool.SQLDB != nil {
			if store, err := auth.NewPostgresUserStore(pool.SQLDB); err == nil {
				m.user = store
			}
		}
	}
	if m.user == nil {
		m.user = auth.NewInMemoryUserStore()
	}

	if database.DB != nil {
		if rdb := database.GetRedis("main"); rdb != nil {
			m.blacklist = auth.NewRedisBlacklist(rdb)
			auth.EnableRedis(rdb)
		}
	}
	if m.blacklist == nil {
		m.blacklist = auth.NewInMemoryBlacklist()
	}

	m.social = auth.NewInMemorySocialStore()

	var rbacStore auth.RBACStore
	if database.DB != nil {
		if pool, ok := database.DB.Postgres["main"]; ok && pool.SQLDB != nil {
			if store, err := auth.NewPostgresRBACStore(pool.SQLDB); err == nil {
				_ = store.EnsureDefaultPermissions()
				rbacStore = store
			}
		}
	}
	if rbacStore == nil {
		rbacStore = auth.NewInMemoryRBACStore()
		_ = rbacStore.EnsureDefaultPermissions()
	}
	m.rbac = auth.NewRBACService(rbacStore)

	var apikeyStore auth.ApiKeyStore
	if database.DB != nil {
		if pool, ok := database.DB.Postgres["main"]; ok && pool.SQLDB != nil {
			if store, err := auth.NewPostgresApiKeyStore(pool.SQLDB); err == nil {
				apikeyStore = store
			}
		}
	}
	if apikeyStore == nil {
		apikeyStore = auth.NewInMemoryApiKeyStore()
	}
	m.apiKeys = auth.NewApiKeyService(apikeyStore)

	m.providers = make(map[string]auth.SocialProvider)
	m.registerProviders(cfg)

	return nil
}

func (m *Module) registerProviders(cfg *config.Config) {
	o := cfg.Auth.OAuth2
	if o.Wechat != nil {
		m.RegisterProvider(auth.NewWechatProvider(o.Wechat.ClientID, o.Wechat.ClientSecret, o.Wechat.RedirectURL))
	}
	if o.Feishu != nil {
		m.RegisterProvider(auth.NewFeishuProvider(o.Feishu.ClientID, o.Feishu.ClientSecret, o.Feishu.RedirectURL))
	}
	if o.QQ != nil {
		m.RegisterProvider(auth.NewQQProvider(o.QQ.ClientID, o.QQ.ClientSecret, o.QQ.RedirectURL))
	}
	if o.Apple != nil {
		m.RegisterProvider(auth.NewAppleProvider(o.Apple.ClientID, o.Apple.TeamID, o.Apple.KeyID, o.Apple.PrivateKey, o.Apple.RedirectURL))
	}
	if o.Huawei != nil {
		m.RegisterProvider(auth.NewHuaweiProvider(o.Huawei.ClientID, o.Huawei.ClientSecret, o.Huawei.RedirectURL))
	}
	if o.Honor != nil {
		m.RegisterProvider(auth.NewHonorProvider(o.Honor.ClientID, o.Honor.ClientSecret, o.Honor.RedirectURL))
	}
}

func (m *Module) RegisterProvider(p auth.SocialProvider) {
	m.providers[p.Name()] = p
}

func (m *Module) Close() error {
	return nil
}

func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.POST("/register", m.register)
	r.POST("/login", m.login)
	r.POST("/refresh", m.refresh)

	for name, provider := range m.providers {
		p := provider
		r.GET("/"+name+"/url", m.authURL(p))
		r.POST("/"+name+"/callback", m.callback(p))
	}

	protected := r.Group("")
	protected.Use(middleware.AuthRequiredWithBlacklist(m.svc, m.blacklist))
	protected.GET("/me", m.me)
	protected.PUT("/profile", m.updateProfile)
	protected.PUT("/password", m.changePassword)
	protected.POST("/logout", m.logout)
	protected.GET("/accounts", m.listAccounts)

	for name := range m.providers {
		n := name
		protected.POST("/"+n+"/bind", m.bind(n))
		protected.POST("/"+n+"/unbind", m.unbind(n))
	}

	admin := r.Group("")
	admin.Use(middleware.AuthRequiredWithBlacklist(m.svc, m.blacklist))
	admin.Use(middleware.RequirePermission(m.rbac, "*", "*"))
	admin.GET("/users", m.listUsers)
	admin.POST("/users", m.createUser)
	admin.GET("/users/:id", m.getUser)
	admin.PUT("/users/:id", m.updateUser)
	admin.DELETE("/users/:id", m.deleteUser)

	// Permission management
	admin.GET("/permissions", m.listPermissions)
	admin.POST("/permissions", m.createPermission)
	admin.GET("/permissions/:id", m.getPermission)
	admin.PUT("/permissions/:id", m.updatePermission)
	admin.DELETE("/permissions/:id", m.deletePermission)

	// Role management
	admin.GET("/roles", m.listRoles)
	admin.POST("/roles", m.createRole)
	admin.PUT("/roles/:name", m.updateRole)
	admin.DELETE("/roles/:name", m.deleteRole)

	// Role-Permission binding
	admin.GET("/roles/:name/permissions", m.getRolePermissions)
	admin.PUT("/roles/:name/permissions", m.setRolePermissions)
	admin.POST("/roles/assign", m.assignRole)

	// User role management
	admin.GET("/users/:id/roles", m.getUserRoles)
	admin.PUT("/users/:id/roles", m.setUserRoles)
	admin.DELETE("/users/:id/roles/:role", m.removeUserRole)
	admin.GET("/users/:id/permissions", m.getUserPermissions)

	protected.POST("/api-keys", m.createAPIKey)
	protected.POST("/api-keys/openclaw", m.createOpenClawAPIKey)
	protected.GET("/api-keys", m.listAPIKeys)
	protected.PUT("/api-keys/:id", m.updateAPIKey)
	protected.DELETE("/api-keys/:id", m.deleteAPIKey)
}

// register 用户注册
// @Summary      用户注册
// @Description  使用用户名/邮箱和密码注册新用户
// @Tags         auth-认证
// @Accept       json
// @Produce      json
// @Param        body  body  auth.RegisterRequest  true  "注册请求"
// @Success      200   {object}  response.Response{data=auth.TokenPair}
// @Failure      400   {object}  response.Response
// @Failure      409   {object}  response.Response
// @Router       /auth/register [post]
func (m *Module) register(c *gin.Context) {
	if !auth.AllowRegistration() {
		response.Fail(c, appErrors.New(appErrors.CodeForbidden, "自助注册已关闭，请联系管理员创建账号"))
		return
	}
	var req auth.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	user, err := m.user.CreateUser(req)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeConflict, err.Error()))
		return
	}

	m.rbac.AssignRole(user.ID, string(auth.RoleUser))

	pair, err := m.svc.GenerateTokenPair(user.ID, user.Username)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeSystemErr, "token 签发失败"))
		return
	}

	m.publishEvent("user.registered", user.ID, c.ClientIP())
	response.Success(c, pair)
}

// login 用户登录
// @Summary      用户密码登录
// @Description  使用用户名/邮箱和密码登录，返回 JWT token 对
// @Tags         auth-认证
// @Accept       json
// @Produce      json
// @Param        body  body  auth.LoginRequest  true  "登录请求"
// @Success      200   {object}  response.Response{data=auth.TokenPair}
// @Failure      400   {object}  response.Response
// @Failure      401   {object}  response.Response
// @Router       /auth/login [post]
func (m *Module) login(c *gin.Context) {
	var req auth.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	guard := auth.DefaultLoginGuard()
	key := strings.ToLower(strings.TrimSpace(req.Username))
	if locked, remaining := guard.Check(c.Request.Context(), key); locked {
		minutes := int(remaining.Minutes()) + 1
		if minutes < 1 {
			minutes = 1
		}
		response.Fail(c, appErrors.New(appErrors.CodeForbidden, fmt.Sprintf("登录失败次数过多，请 %d 分钟后再试", minutes)))
		return
	}

	user, err := m.user.VerifyPassword(req.Username, req.Password)
	if err != nil {
		guard.Fail(c.Request.Context(), key)
		response.Fail(c, appErrors.New(appErrors.CodeUnauth, "用户名或密码错误"))
		return
	}
	guard.Success(c.Request.Context(), key)

	pair, err := m.svc.GenerateTokenPair(user.ID, user.Username)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeSystemErr, "token 签发失败"))
		return
	}

	m.publishEvent("user.login", user.ID, c.ClientIP())
	response.Success(c, pair)
}

// refresh 刷新 Token
// @Summary      刷新访问令牌
// @Description  使用 refresh_token 获取新的 access_token
// @Tags         auth-认证
// @Accept       json
// @Produce      json
// @Param        body  body  object{refresh_token=string}  true  "刷新令牌"
// @Success      200   {object}  response.Response{data=auth.TokenPair}
// @Failure      401   {object}  response.Response
// @Router       /auth/refresh [post]
func (m *Module) refresh(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "缺少 refresh_token 参数")
		return
	}

	pair, err := m.svc.RefreshAccessToken(req.RefreshToken)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeUnauth, err.Error()))
		return
	}

	response.Success(c, pair)
}

// authURL 获取第三方授权 URL
// @Summary      获取 OAuth 授权 URL
// @Description  获取指定第三方登录平台的授权跳转 URL
// @Tags         auth-社交登录
// @Produce      json
// @Param        provider  path  string  true  "平台名称: wechat/feishu/qq/apple/huawei/honor"
// @Success      200  {object}  response.Response{data=object{provider=string,auth_url=string,state=string}}
// @Router       /auth/{provider}/url [get]
func (m *Module) authURL(p auth.SocialProvider) gin.HandlerFunc {
	return func(c *gin.Context) {
		state := fmt.Sprintf("%d", time.Now().UnixNano())
		url := p.AuthURL(state)
		response.Success(c, gin.H{
			"provider": p.Name(),
			"auth_url": url,
			"state":    state,
		})
	}
}

// callback OAuth 回调处理
// @Summary      OAuth 登录回调
// @Description  第三方登录授权回调处理，自动注册或登录
// @Tags         auth-社交登录
// @Produce      json
// @Param        provider  path   string  true  "平台名称"
// @Param        code      query  string  true  "授权码"
// @Success      200  {object}  response.Response{data=auth.TokenPair}
// @Failure      400  {object}  response.Response
// @Router       /auth/{provider}/callback [post]
func (m *Module) callback(p auth.SocialProvider) gin.HandlerFunc {
	return func(c *gin.Context) {
		code := c.Query("code")
		if code == "" {
			response.ParamErr(c, "缺少 code 参数")
			return
		}

		accessToken, err := p.Exchange(c.Request.Context(), code)
		if err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
			return
		}

		userInfo, err := p.GetUserInfo(c.Request.Context(), accessToken)
		if err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
			return
		}

		existing, _ := m.social.FindByProvider(p.Name(), userInfo.OpenID)
		if existing != nil {
			pair, err := m.svc.GenerateTokenPair(existing.UserID, userInfo.Nickname)
			if err != nil {
				response.Fail(c, appErrors.New(appErrors.CodeSystemErr, "token 签发失败"))
				return
			}
			response.Success(c, pair)
			return
		}

		user, err := m.user.CreateUser(auth.RegisterRequest{
			Username: fmt.Sprintf("%s_%s", p.Name(), userInfo.OpenID[:8]),
			Password: fmt.Sprintf("oauth_%s_%d", p.Name(), time.Now().Unix()),
			Nickname: userInfo.Nickname,
		})
		if err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeSystemErr, "创建用户失败"))
			return
		}

		_ = m.social.Bind(c.Request.Context(), user.ID, p.Name(), userInfo)
		m.rbac.AssignRole(user.ID, string(auth.RoleUser))

		pair, err := m.svc.GenerateTokenPair(user.ID, user.Username)
		if err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeSystemErr, "token 签发失败"))
			return
		}

		m.publishEvent("user.registered", user.ID, c.ClientIP())
		response.Success(c, pair)
	}
}

// bind 绑定社交账号
// @Summary      绑定第三方社交账号
// @Description  将当前登录用户与第三方社交账号绑定
// @Tags         auth-社交登录
// @Accept       json
// @Produce      json
// @Param        provider  path  string  true  "平台名称: wechat/feishu/qq/apple/huawei/honor"
// @Param        body      body  object{code=string}  true  "授权码"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      409  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/{provider}/bind [post]
func (m *Module) bind(name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := m.providers[name]
		if !ok {
			response.ParamErr(c, fmt.Sprintf("不支持的登录方式: %s", name))
			return
		}

		var req struct {
			Code string `json:"code" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ParamErr(c, "缺少 code 参数")
			return
		}

		accessToken, err := p.Exchange(c.Request.Context(), req.Code)
		if err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
			return
		}

		userInfo, err := p.GetUserInfo(c.Request.Context(), accessToken)
		if err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
			return
		}

		userID := c.GetUint("user_id")
		if err := m.social.Bind(c.Request.Context(), userID, name, userInfo); err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeConflict, err.Error()))
			return
		}

		response.Success(c, gin.H{"message": fmt.Sprintf("已绑定 %s 账号", name)})
	}
}

// unbind 解绑社交账号
// @Summary      解绑社交账号
// @Description  当前登录用户解绑已绑定的第三方社交账号
// @Tags         auth-社交登录
// @Produce      json
// @Param        provider  path  string  true  "平台名称"
// @Success      200  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/{provider}/unbind [post]
func (m *Module) unbind(name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetUint("user_id")
		if err := m.social.Unbind(c.Request.Context(), userID, name); err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
			return
		}
		response.Success(c, gin.H{"message": fmt.Sprintf("已解绑 %s 账号", name)})
	}
}

// logout 用户注销
// @Summary      用户注销
// @Description  将当前 JWT token 加入黑名单，立即失效
// @Tags         auth-认证
// @Produce      json
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/logout [post]
func (m *Module) logout(c *gin.Context) {
	userID := c.GetUint("user_id")

	header := c.GetHeader("Authorization")
	if len(header) > 7 && (header[:7] == "Bearer " || header[:7] == "bearer ") {
		tokenStr := header[7:]
		if claims, err := m.svc.ValidateAccessToken(tokenStr); err == nil {
			_ = m.blacklist.Revoke(context.Background(), claims.ID, claims.ExpiresAt.Time)
		}
	}

	m.publishEvent("user.logout", userID, c.ClientIP())
	response.Success(c, gin.H{"message": "已登出"})
}

// me 获取当前用户信息
// @Summary      获取当前用户信息
// @Description  返回当前登录用户的详细信息
// @Tags         auth-用户
// @Produce      json
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/me [get]
func (m *Module) me(c *gin.Context) {
	userID := c.GetUint("user_id")

	user, err := m.user.FindByID(userID)
	if err != nil {
		response.FailCode(c, appErrors.CodeNotFound)
		return
	}

	permissions, err := m.rbac.GetUserPermissions(userID)
	if err != nil {
		permissions = nil
	}
	response.Success(c, gin.H{
		"id":          user.ID,
		"username":    user.Username,
		"nickname":    user.Nickname,
		"roles":       m.rbac.GetRoles(userID),
		"permissions": permissions,
	})
}

// updateProfile 更新个人信息
// @Summary      更新个人信息
// @Description  更新当前登录用户的昵称、邮箱、头像、手机号等
// @Tags         auth-用户
// @Accept       json
// @Produce      json
// @Param        body  body  auth.UpdateUserRequest  true  "用户信息"
// @Success      200   {object}  response.Response
// @Failure      400   {object}  response.Response
// @Failure      401   {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/profile [put]
func (m *Module) updateProfile(c *gin.Context) {
	userID := c.GetUint("user_id")

	var req auth.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	user, err := m.user.UpdateUser(userID, req)
	if err != nil {
		response.FailCode(c, appErrors.CodeNotFound)
		return
	}

	response.Success(c, gin.H{
		"id":         user.ID,
		"username":   user.Username,
		"nickname":   user.Nickname,
		"email":      user.Email,
		"avatar_url": user.AvatarURL,
		"phone":      user.Phone,
	})
}

// changePassword 修改密码
// @Summary      修改密码
// @Description  当前登录用户修改自己的密码
// @Tags         auth-用户
// @Accept       json
// @Produce      json
// @Param        body  body  auth.ChangePasswordRequest  true  "旧密码和新密码"
// @Success      200   {object}  response.Response
// @Failure      400   {object}  response.Response
// @Failure      401   {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/password [put]
func (m *Module) changePassword(c *gin.Context) {
	userID := c.GetUint("user_id")

	var req auth.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	if err := m.user.ChangePassword(userID, req.OldPassword, req.NewPassword); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeUnauth, err.Error()))
		return
	}

	response.Success(c, gin.H{"message": "密码已修改"})
}

// createUser 管理员创建用户
// @Summary      管理员创建用户
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users [post]
func (m *Module) createUser(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required,min=3,max=32"`
		Password string `json:"password" binding:"required,min=6,max=128"`
		Nickname string `json:"nickname"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Role     string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	role := req.Role
	if role == "" {
		role = string(auth.RoleUser)
	}
	if role != string(auth.RoleAdmin) && role != string(auth.RoleUser) {
		response.ParamErr(c, "角色只能是 admin 或 user")
		return
	}
	user, err := m.user.CreateUser(auth.RegisterRequest{
		Username: req.Username, Password: req.Password, Nickname: req.Nickname,
	})
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeConflict, err.Error()))
		return
	}
	if req.Email != "" || req.Phone != "" {
		email, phone := req.Email, req.Phone
		if _, err := m.user.UpdateUser(user.ID, auth.UpdateUserRequest{Email: &email, Phone: &phone}); err != nil {
			logger.Warn().Err(err).Uint("user_id", user.ID).Msg("auth: 更新用户邮箱/手机号失败")
		}
	}
	if err := m.rbac.AssignRole(user.ID, role); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeSystemErr, "分配角色失败: "+err.Error()))
		return
	}
	m.publishEvent("user.created", user.ID, c.ClientIP())
	response.Success(c, gin.H{"id": user.ID, "username": user.Username, "nickname": user.Nickname, "role": role})
}

// listUsers 用户列表（管理员）
// @Summary      获取用户列表
// @Description  管理员分页查询所有用户
// @Tags         auth-管理
// @Produce      json
// @Param        page      query  int     false  "页码（默认1）"
// @Param        page_size query  int     false  "每页数量（默认20）"
// @Param        search    query  string  false  "搜索关键词"
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users [get]
func (m *Module) listUsers(c *gin.Context) {
	page := 1
	pageSize := 20
	if p, err := parseInt(c.Query("page"), 1); err == nil {
		page = p
	}
	if ps, err := parseInt(c.Query("page_size"), 20); err == nil {
		pageSize = ps
	}
	search := c.Query("search")

	users, total, err := m.user.ListUsers(page, pageSize, search)
	if err != nil {
		response.FailCode(c, appErrors.CodeSystemErr)
		return
	}

	response.Success(c, gin.H{
		"data":  users,
		"total": total,
		"page":  page,
		"size":  pageSize,
	})
}

// getUser 获取用户详情（管理员）
// @Summary      获取指定用户详情
// @Description  管理员根据 ID 查询用户详细信息
// @Tags         auth-管理
// @Produce      json
// @Param        id    path  int  true  "用户 ID"
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users/{id} [get]
func (m *Module) getUser(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的用户 ID")
		return
	}

	user, err := m.user.FindByID(id)
	if err != nil {
		response.FailCode(c, appErrors.CodeNotFound)
		return
	}

	response.Success(c, gin.H{
		"id":         user.ID,
		"username":   user.Username,
		"nickname":   user.Nickname,
		"email":      user.Email,
		"avatar_url": user.AvatarURL,
		"phone":      user.Phone,
		"status":     user.Status,
		"created_at": user.CreatedAt,
		"updated_at": user.UpdatedAt,
		"roles":      m.rbac.GetRoles(user.ID),
	})
}

// updateUser 更新用户（管理员）
// @Summary      管理员更新用户信息
// @Description  管理员修改指定用户的资料
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Param        id    path  int                   true  "用户 ID"
// @Param        body  body  auth.UpdateUserRequest  true  "用户信息"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users/{id} [put]
func (m *Module) updateUser(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的用户 ID")
		return
	}

	var req auth.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	user, err := m.user.UpdateUser(id, req)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
		return
	}

	response.Success(c, gin.H{
		"id":         user.ID,
		"username":   user.Username,
		"nickname":   user.Nickname,
		"email":      user.Email,
		"avatar_url": user.AvatarURL,
		"phone":      user.Phone,
		"status":     user.Status,
	})
}

// deleteUser 删除用户（管理员）
// @Summary      管理员删除用户
// @Description  管理员根据 ID 删除指定用户
// @Tags         auth-管理
// @Produce      json
// @Param        id  path  int  true  "用户 ID"
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users/{id} [delete]
func (m *Module) deleteUser(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的用户 ID")
		return
	}

	if err := m.user.DeleteUser(id); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
		return
	}

	m.publishEvent("user.deleted", id, c.ClientIP())
	response.Success(c, gin.H{"message": "用户已删除"})
}

func parseInt(s string, defaultVal int) (int, error) {
	if s == "" {
		return defaultVal, nil
	}
	var v int
	_, err := fmt.Sscanf(s, "%d", &v)
	if err != nil {
		return defaultVal, err
	}
	if v <= 0 {
		return defaultVal, nil
	}
	return v, nil
}

func parseUint(s string) (uint, error) {
	var v uint
	_, err := fmt.Sscanf(s, "%d", &v)
	if err != nil {
		return 0, err
	}
	return v, nil
}

// parseAPIKeyExpiresIn 解析 API Key 有效期。
// 未传字段保持历史兼容（永久有效）；显式永久必须传 never；
// 空字符串、非正时长、非法格式一律报错，避免静默变成永久 Key。
func parseAPIKeyExpiresIn(raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil, fmt.Errorf("expires_in 不能为空；永久有效请显式传 never")
	}
	if strings.EqualFold(value, "never") {
		return nil, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return nil, fmt.Errorf("expires_in 格式错误；请传 never 或正时长（如 720h）")
	}
	t := time.Now().Add(d)
	return &t, nil
}

func hasUnsafeAPIKeyName(name string) bool {
	return strings.ContainsAny(name, "\r\n\t")
}

// normalizeUserAPIKeyScopes 规范化普通 API Key 作用域：非管理员不得申请 *:* / * / integration:manage，
// 缺省为常规读写作用域（管理员缺省 *:*）。
func normalizeUserAPIKeyScopes(raw string, allowGlobal bool) (string, error) {
	seen := map[string]bool{}
	var scopes []string
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	}) {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		if item == "*" || item == "*:*" || item == "integration:manage" {
			if !allowGlobal {
				return "", fmt.Errorf("非管理员 API Key 不允许使用全局作用域 %s", item)
			}
			seen[item] = true
			scopes = append(scopes, item)
			continue
		}
		// 保留历史自定义作用域（如 task:read），它们不会触发模块级写权限。
		seen[item] = true
		scopes = append(scopes, item)
	}
	if len(scopes) == 0 {
		if allowGlobal {
			return "*:*", nil
		}
		return "owner:read,owner:write", nil
	}
	return strings.Join(scopes, ","), nil
}

func normalizeAPIKeyScopes(raw string) string {
	seen := map[string]bool{}
	var scopes []string
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	}) {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		scopes = append(scopes, item)
	}
	if len(scopes) == 0 {
		return "*:*"
	}
	return strings.Join(scopes, ",")
}

var allowedOpenClawScopes = map[string]bool{
	"owner:read":             true,
	"owner:write":            true,
	"customer:read":          true,
	"customer:order_request": true,
	"integration:manage":     true,
	"*":                      true,
	"*:*":                    true,
}

func normalizeOpenClawScopes(raw string, allowGlobal bool) (string, error) {
	seen := map[string]bool{}
	var scopes []string
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	}) {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		if !allowedOpenClawScopes[item] && item != "owner:*" && item != "customer:*" {
			return "", fmt.Errorf("不支持的权限范围: %s", item)
		}
		if (item == "*:*" || item == "*" || item == "integration:manage") && !allowGlobal {
			return "", fmt.Errorf("OpenClaw 集成 Key 不允许使用权限 %s，仅管理员可创建全局 Key", item)
		}
		seen[item] = true
		scopes = append(scopes, item)
	}
	if len(scopes) == 0 {
		return "", fmt.Errorf("至少选择一个权限范围")
	}
	return strings.Join(scopes, ","), nil
}

func openClawKeyResponse(key *auth.GeneratedKey) gin.H {
	return gin.H{
		"id":         key.ID,
		"name":       key.Name,
		"key_prefix": key.KeyPrefix,
		"raw_key":    key.RawKey,
		"scopes":     key.Scopes,
		"expires_at": key.ExpiresAt,
		"client":     "openclaw",
	}
}

// createAPIKey 创建 API 密钥
// @Summary      创建 API 密钥
// @Description  为当前用户创建一个新的 API 访问密钥
// @Tags         auth-API密钥
// @Accept       json
// @Produce      json
// @Param        body  body  object{name=string,scopes=string,expires_in=string}  true  "密钥信息"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/api-keys [post]
func (m *Module) createAPIKey(c *gin.Context) {
	userID := c.GetUint("user_id")
	isAdmin := m.rbac != nil && m.rbac.HasPermission(userID, "*", "*")

	var req struct {
		Name      string  `json:"name" binding:"required"`
		Scopes    string  `json:"scopes"`
		ExpiresIn *string `json:"expires_in"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		response.ParamErr(c, "密钥名称不能为空")
		return
	}

	scopes, err := normalizeUserAPIKeyScopes(req.Scopes, isAdmin)
	if err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	expiresAt, err := parseAPIKeyExpiresIn(req.ExpiresIn)
	if err != nil {
		response.ParamErr(c, err.Error())
		return
	}

	key, err := m.apiKeys.GenerateKey(strings.TrimSpace(req.Name), userID, scopes, expiresAt)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
		return
	}

	response.Success(c, gin.H{
		"id":         key.ID,
		"name":       key.Name,
		"key_prefix": key.KeyPrefix,
		"raw_key":    key.RawKey,
		"scopes":     key.Scopes,
		"expires_at": key.ExpiresAt,
	})
}

// createOpenClawAPIKey 创建 OpenClaw 专用永久集成 Key。
// 默认读写（owner:read,owner:write），允许通过 scopes 或 access(read/readwrite/global) 调整权限；
// access=global / *:* / integration:manage 仅管理员可创建，用于跨模块全局 OpenClaw 集成。
func (m *Module) createOpenClawAPIKey(c *gin.Context) {
	userID := c.GetUint("user_id")
	isAdmin := m.rbac != nil && m.rbac.HasPermission(userID, "*", "*")

	var req struct {
		Name   string `json:"name"`
		Scopes string `json:"scopes"`
		Access string `json:"access"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeParamErr, "请求体必须是 JSON 对象"))
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "OpenClaw 集成"
	}

	rawScopes := strings.TrimSpace(req.Scopes)
	if rawScopes == "" {
		switch strings.ToLower(strings.TrimSpace(req.Access)) {
		case "", "write", "readwrite", "read_write", "rw":
			rawScopes = "owner:read,owner:write"
		case "read", "readonly", "read_only", "ro":
			rawScopes = "owner:read"
		case "global", "all":
			if !isAdmin {
				response.Fail(c, appErrors.New(appErrors.CodeForbidden, "仅管理员可创建全局 OpenClaw Key"))
				return
			}
			rawScopes = "*:*"
		default:
			response.Fail(c, appErrors.New(appErrors.CodeParamErr, "access 仅支持 read、readwrite 或 global"))
			return
		}
	}

	scopes, err := normalizeOpenClawScopes(rawScopes, isAdmin)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeParamErr, err.Error()))
		return
	}

	key, err := m.apiKeys.GenerateKey(name, userID, scopes, nil)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
		return
	}
	response.Success(c, openClawKeyResponse(key))
}

// listAPIKeys 获取 API 密钥列表
// @Summary      获取 API 密钥列表
// @Description  获取当前用户的所有 API 密钥（管理员可查看全部）
// @Tags         auth-API密钥
// @Produce      json
// @Param        page      query  int     false  "页码（默认1）"
// @Param        page_size query  int     false  "每页数量（默认20）"
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/api-keys [get]
func (m *Module) listAPIKeys(c *gin.Context) {
	userID := c.GetUint("user_id")
	isAdmin := m.rbac.IsAdmin(userID)

	if isAdmin {
		page, _ := parseInt(c.Query("page"), 1)
		pageSize, _ := parseInt(c.Query("page_size"), 20)
		keys, total, err := m.apiKeys.ListAll(page, pageSize)
		if err != nil {
			response.FailCode(c, appErrors.CodeSystemErr)
			return
		}
		response.Success(c, gin.H{
			"data":  keys,
			"total": total,
			"page":  page,
			"size":  pageSize,
		})
		return
	}

	keys, _ := m.apiKeys.ListByUser(userID)
	response.Success(c, keys)
}

// updateAPIKey 更新 API 密钥
// @Summary      更新 API 密钥
// @Description  更新指定 API 密钥的名称、权限范围或状态
// @Tags         auth-API密钥
// @Accept       json
// @Produce      json
// @Param        id    path  int     true  "密钥 ID"
// @Param        body  body  object{name=string,scopes=string,status=string}  true  "更新内容"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/api-keys/{id} [put]
func (m *Module) updateAPIKey(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的密钥 ID")
		return
	}

	userID := c.GetUint("user_id")
	isAdmin := m.rbac.IsAdmin(userID)

	if !isAdmin {
		keys, _ := m.apiKeys.ListByUser(userID)
		owns := false
		for _, k := range keys {
			if k.ID == id {
				owns = true
				break
			}
		}
		if !owns {
			response.FailCode(c, appErrors.CodeForbidden)
			return
		}
	}

	var req struct {
		Name   *string `json:"name,omitempty"`
		Scopes *string `json:"scopes,omitempty"`
		Status *string `json:"status,omitempty"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	updates := map[string]any{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			response.ParamErr(c, "密钥名称不能为空")
			return
		}
		updates["name"] = name
	}
	if req.Scopes != nil {
		scopes, err := normalizeUserAPIKeyScopes(*req.Scopes, isAdmin)
		if err != nil {
			response.ParamErr(c, err.Error())
			return
		}
		updates["scopes"] = scopes
	}
	if req.Status != nil {
		status := strings.TrimSpace(*req.Status)
		if status != "active" && status != "disabled" {
			response.ParamErr(c, "status 仅支持 active / disabled")
			return
		}
		updates["status"] = status
	}

	if err := m.apiKeys.Update(id, updates); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
		return
	}

	response.Success(c, gin.H{"message": "密钥已更新"})
}

// deleteAPIKey 删除 API 密钥
// @Summary      删除 API 密钥
// @Description  删除指定 ID 的 API 密钥
// @Tags         auth-API密钥
// @Produce      json
// @Param        id  path  int  true  "密钥 ID"
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/api-keys/{id} [delete]
func (m *Module) deleteAPIKey(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的密钥 ID")
		return
	}

	userID := c.GetUint("user_id")
	isAdmin := m.rbac.IsAdmin(userID)

	if !isAdmin {
		keys, _ := m.apiKeys.ListByUser(userID)
		owns := false
		for _, k := range keys {
			if k.ID == id {
				owns = true
				break
			}
		}
		if !owns {
			response.FailCode(c, appErrors.CodeForbidden)
			return
		}
	}

	if err := m.apiKeys.Delete(id); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
		return
	}

	response.Success(c, gin.H{"message": "密钥已删除"})
}

// listAccounts 获取绑定的社交账号
// @Summary      获取绑定的社交账号列表
// @Description  返回当前用户已绑定的全部第三方社交账号
// @Tags         auth-社交登录
// @Produce      json
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/accounts [get]
func (m *Module) listAccounts(c *gin.Context) {
	userID := c.GetUint("user_id")
	accounts, _ := m.social.ListByUser(userID)
	response.Success(c, accounts)
}

// ---- Permission Management ----

// listPermissions 权限列表
// @Summary      获取权限列表
// @Description  管理员获取所有权限定义
// @Tags         auth-管理
// @Produce      json
// @Success      200  {object}  response.Response{data=[]auth.Permission}
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/permissions [get]
func (m *Module) listPermissions(c *gin.Context) {
	permissions, err := m.rbac.ListPermissions()
	if err != nil {
		response.FailCode(c, appErrors.CodeSystemErr)
		return
	}
	response.Success(c, permissions)
}

// createPermission 创建权限
// @Summary      创建权限
// @Description  管理员创建新的权限定义
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Param        body  body  object{name=string,resource=string,action=string}  true  "权限信息"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      409  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/permissions [post]
func (m *Module) createPermission(c *gin.Context) {
	var req struct {
		Name     string `json:"name" binding:"required"`
		Resource string `json:"resource" binding:"required"`
		Action   string `json:"action" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	perm, err := m.rbac.CreatePermission(req.Name, req.Resource, req.Action)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeConflict, err.Error()))
		return
	}
	response.Success(c, perm)
}

// getPermission 获取权限详情
// @Summary      获取权限详情
// @Description  管理员根据 ID 获取权限详情
// @Tags         auth-管理
// @Produce      json
// @Param        id   path  int  true  "权限 ID"
// @Success      200  {object}  response.Response{data=auth.Permission}
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/permissions/{id} [get]
func (m *Module) getPermission(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的权限 ID")
		return
	}

	perm, err := m.rbac.GetPermissionByID(id)
	if err != nil {
		response.FailCode(c, appErrors.CodeNotFound)
		return
	}
	response.Success(c, perm)
}

// updatePermission 更新权限
// @Summary      更新权限
// @Description  管理员更新权限定义
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Param        id    path  int     true  "权限 ID"
// @Param        body  body  object{name=string,resource=string,action=string}  true  "权限信息"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/permissions/{id} [put]
func (m *Module) updatePermission(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的权限 ID")
		return
	}

	var req struct {
		Name     string `json:"name" binding:"required"`
		Resource string `json:"resource" binding:"required"`
		Action   string `json:"action" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	if err := m.rbac.UpdatePermission(id, req.Name, req.Resource, req.Action); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
		return
	}
	response.Success(c, gin.H{"message": "权限已更新"})
}

// deletePermission 删除权限
// @Summary      删除权限
// @Description  管理员删除权限定义
// @Tags         auth-管理
// @Produce      json
// @Param        id   path  int  true  "权限 ID"
// @Success      200  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/permissions/{id} [delete]
func (m *Module) deletePermission(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的权限 ID")
		return
	}

	if err := m.rbac.DeletePermission(id); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
		return
	}
	response.Success(c, gin.H{"message": "权限已删除"})
}

// ---- Role Management ----

// listRoles 角色列表
// @Summary      获取角色列表
// @Description  管理员获取所有角色
// @Tags         auth-管理
// @Produce      json
// @Success      200  {object}  response.Response{data=[]auth.RoleModel}
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/roles [get]
func (m *Module) listRoles(c *gin.Context) {
	roles, err := m.rbac.ListRoles()
	if err != nil {
		response.FailCode(c, appErrors.CodeSystemErr)
		return
	}
	response.Success(c, roles)
}

// createRole 创建角色
// @Summary      创建角色
// @Description  管理员创建新的角色
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Param        body  body  object{name=string}  true  "角色名称"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      409  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/roles [post]
func (m *Module) createRole(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	if err := m.rbac.CreateRole(req.Name); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeConflict, err.Error()))
		return
	}
	response.Success(c, gin.H{"message": "角色已创建"})
}

// updateRole 更新角色
// @Summary      更新角色
// @Description  管理员更新角色名称
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Param        name  path  string  true  "原角色名称"
// @Param        body  body  object{name=string}  true  "新角色名称"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      409  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/roles/{name} [put]
func (m *Module) updateRole(c *gin.Context) {
	oldName := c.Param("name")
	if oldName == "" {
		response.ParamErr(c, "角色名称不能为空")
		return
	}

	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	if err := m.rbac.UpdateRole(oldName, req.Name); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeConflict, err.Error()))
		return
	}
	response.Success(c, gin.H{"message": "角色已更新"})
}

// deleteRole 删除角色
// @Summary      删除角色
// @Description  管理员删除角色
// @Tags         auth-管理
// @Produce      json
// @Param        name  path  string  true  "角色名称"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/roles/{name} [delete]
func (m *Module) deleteRole(c *gin.Context) {
	name := c.Param("name")
	if name == "" {
		response.ParamErr(c, "角色名称不能为空")
		return
	}

	if err := m.rbac.DeleteRole(name); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeForbidden, err.Error()))
		return
	}
	response.Success(c, gin.H{"message": "角色已删除"})
}

// ---- Role-Permission Binding ----

// getRolePermissions 获取角色权限
// @Summary      获取角色权限
// @Description  管理员获取指定角色的权限列表
// @Tags         auth-管理
// @Produce      json
// @Param        name  path  string  true  "角色名称"
// @Success      200  {object}  response.Response{data=[]auth.Permission}
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/roles/{name}/permissions [get]
func (m *Module) getRolePermissions(c *gin.Context) {
	name := c.Param("name")
	if name == "" {
		response.ParamErr(c, "角色名称不能为空")
		return
	}

	permissions, err := m.rbac.GetRolePermissions(name)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
		return
	}
	response.Success(c, permissions)
}

// setRolePermissions 设置角色权限
// @Summary      设置角色权限
// @Description  全量替换角色的权限列表
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Param        name  path  string  true  "角色名称"
// @Param        body  body  object{permission_ids=[]uint}  true  "权限ID列表"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/roles/{name}/permissions [put]
func (m *Module) setRolePermissions(c *gin.Context) {
	name := c.Param("name")
	if name == "" {
		response.ParamErr(c, "角色名称不能为空")
		return
	}

	var req struct {
		PermissionIDs []uint `json:"permission_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	if err := m.rbac.SetRolePermissions(name, req.PermissionIDs); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeParamErr, err.Error()))
		return
	}
	response.Success(c, gin.H{"message": "角色权限已更新"})
}

// ---- User Role Management ----

// getUserRoles 获取用户角色
// @Summary      获取用户角色
// @Description  管理员获取指定用户的所有角色
// @Tags         auth-管理
// @Produce      json
// @Param        id   path  int  true  "用户 ID"
// @Success      200  {object}  response.Response{data=[]string}
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users/{id}/roles [get]
func (m *Module) getUserRoles(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的用户 ID")
		return
	}

	roles := m.rbac.GetRoles(id)
	response.Success(c, roles)
}

// setUserRoles 设置用户角色
// @Summary      设置用户角色
// @Description  设置用户角色（覆盖已有角色）
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Param        id    path  int     true  "用户 ID"
// @Param        body  body  object{roles=[]string}  true  "角色列表"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users/{id}/roles [put]
func (m *Module) setUserRoles(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的用户 ID")
		return
	}

	var req struct {
		Roles []string `json:"roles" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	// Remove all existing roles and assign new ones
	currentRoles := m.rbac.GetRoles(id)
	for _, role := range currentRoles {
		_ = m.rbac.RemoveUserRole(id, role)
	}
	for _, role := range req.Roles {
		if err := m.rbac.AssignRole(id, role); err != nil {
			response.Fail(c, appErrors.New(appErrors.CodeParamErr, err.Error()))
			return
		}
	}

	response.Success(c, gin.H{"message": "用户角色已更新"})
}

// removeUserRole 移除用户角色
// @Summary      移除用户角色
// @Description  管理员移除指定用户的某个角色
// @Tags         auth-管理
// @Produce      json
// @Param        id    path  int     true  "用户 ID"
// @Param        role  path  string  true  "角色名称"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users/{id}/roles/{role} [delete]
func (m *Module) removeUserRole(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的用户 ID")
		return
	}

	role := c.Param("role")
	if role == "" {
		response.ParamErr(c, "角色名称不能为空")
		return
	}

	if err := m.rbac.RemoveUserRole(id, role); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
		return
	}
	response.Success(c, gin.H{"message": "已移除用户角色"})
}

// getUserPermissions 获取用户权限
// @Summary      获取用户权限
// @Description  管理员获取指定用户通过角色继承的所有权限
// @Tags         auth-管理
// @Produce      json
// @Param        id   path  int  true  "用户 ID"
// @Success      200  {object}  response.Response{data=[]auth.Permission}
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/users/{id}/permissions [get]
func (m *Module) getUserPermissions(c *gin.Context) {
	id, err := parseUint(c.Param("id"))
	if err != nil {
		response.ParamErr(c, "无效的用户 ID")
		return
	}

	permissions, err := m.rbac.GetUserPermissions(id)
	if err != nil {
		response.FailCode(c, appErrors.CodeSystemErr)
		return
	}
	response.Success(c, permissions)
}

// assignRole 分配角色（管理员）
// @Summary      分配用户角色
// @Description  管理员为指定用户分配角色
// @Tags         auth-管理
// @Accept       json
// @Produce      json
// @Param        body  body  object{user_id=int,role=string}  true  "用户 ID 和角色"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Security     BearerAuth
// @Router       /auth/roles/assign [post]
func (m *Module) assignRole(c *gin.Context) {
	var req struct {
		UserID uint   `json:"user_id" binding:"required"`
		Role   string `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "请求格式错误: "+err.Error())
		return
	}

	if err := m.rbac.AssignRole(req.UserID, req.Role); err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeParamErr, err.Error()))
		return
	}
	response.Success(c, gin.H{"message": "角色已分配"})
}

func (m *Module) publishEvent(topic string, userID uint, ip string) {
	if m.bus == nil {
		return
	}
	_ = m.bus.Publish(context.Background(), topic, eventbus.Event{
		Source: "auth",
		Payload: map[string]any{
			"user_id": userID,
			"ip":      ip,
			"time":    time.Now().Format(time.RFC3339),
		},
	})
}

func (m *Module) AuthMiddleware() gin.HandlerFunc {
	return middleware.AuthRequiredWithBlacklist(m.svc, m.blacklist)
}

// APIKeyOrJWTMiddleware 同时接受 X-API-Key 与 Bearer JWT。
// API Key 认证时会把 api_key_scopes 写入上下文，供 RequireScope 校验。
func (m *Module) APIKeyOrJWTMiddleware() gin.HandlerFunc {
	return middleware.APIKeyOrJWT(m.apiKeys, m.svc, m.blacklist)
}

// RBAC 暴露 RBAC 服务，供其他模块挂载权限中间件（middleware.RequirePermission）
// 与幂等播种权限点（feature-V2 项目开发管理模块引入）
func (m *Module) RBAC() *auth.RBACService {
	return m.rbac
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
