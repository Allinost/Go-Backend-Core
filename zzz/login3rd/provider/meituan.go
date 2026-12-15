package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MeituanProvider 美团消费者端 Provider（团购/酒店共用登录态）。
type MeituanProvider struct {
	client *http.Client
}

// NewMeituanProvider 创建美团 Provider。
func NewMeituanProvider() *MeituanProvider {
	return &MeituanProvider{
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 8 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
	}
}

func (p *MeituanProvider) ID() string { return "meituan" }

func (p *MeituanProvider) AutoLogin(ctx context.Context, username, password string) (*SessionData, error) {
	return nil, fmt.Errorf("美团自动登录需通过浏览器远程登录方式: %w", ErrNotSupported)
}

// Verify 验证美团会话：优先检查登录 Cookie token2，再访问个人中心确认未跳转登录页。
func (p *MeituanProvider) Verify(ctx context.Context, session *SessionData) (bool, error) {
	if session == nil || len(session.Cookies) == 0 {
		return false, nil
	}
	if !hasAnyCookie(session.Cookies, "token2", "u") {
		return false, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://i.meituan.com/", nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 16_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.6 Mobile/15E148 Safari/604.1")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	addCookies(req, session.Cookies)

	resp, err := p.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	finalURL := ""
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = strings.ToLower(resp.Request.URL.String())
	}
	if strings.Contains(finalURL, "passport.meituan.com") || strings.Contains(finalURL, "login") {
		return false, nil
	}
	text := string(body)
	if strings.Contains(text, "passport.meituan.com") && strings.Contains(text, "登录") {
		return false, nil
	}
	return true, nil
}

func (p *MeituanProvider) Refresh(ctx context.Context, session *SessionData) (*SessionData, error) {
	return nil, fmt.Errorf("美团不支持 token 刷新: %w", ErrNotSupported)
}
