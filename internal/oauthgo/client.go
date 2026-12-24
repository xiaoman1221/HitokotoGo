package oauthgo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxResponseBytes = 1 << 20

type Client struct {
	http *http.Client
}

type Provider struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Category    string `json:"category,omitempty"`
}

type LoginResponse struct {
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Type   string `json:"type"`
	URL    string `json:"url"`
	QRCode string `json:"qrcode"`
}

type CallbackResponse struct {
	Code        int    `json:"code"`
	Msg         string `json:"msg"`
	Type        string `json:"type"`
	AccessToken string `json:"access_token"`
	SocialUID   string `json:"social_uid"`
	FaceImg     string `json:"faceimg"`
	Nickname    string `json:"nickname"`
	Location    string `json:"location"`
	Gender      string `json:"gender"`
	IP          string `json:"ip"`
}

func NewClient() *Client {
	return &Client{http: &http.Client{Timeout: 12 * time.Second}}
}

// Login calls the rainbow-compatible act=login endpoint and returns the
// third-party authorization URL.
func (c *Client) Login(ctx context.Context, baseURL, appID, appKey, provider, redirectURI string) (LoginResponse, error) {
	query := url.Values{
		"act":          {"login"},
		"appid":        {appID},
		"appkey":       {appKey},
		"type":         {provider},
		"redirect_uri": {redirectURI},
	}
	var response LoginResponse
	if err := c.getJSON(ctx, strings.TrimRight(baseURL, "/")+"/connect.php?"+query.Encode(), &response); err != nil {
		return LoginResponse{}, err
	}
	if response.Code != 0 {
		return LoginResponse{}, fmt.Errorf("OauthGo 返回错误(%d): %s", response.Code, messageOr(response.Msg))
	}
	if strings.TrimSpace(response.URL) == "" {
		return LoginResponse{}, fmt.Errorf("OauthGo 未返回授权跳转地址")
	}
	return response, nil
}

// Callback exchanges the one-time code for third-party user information.
func (c *Client) Callback(ctx context.Context, baseURL, appID, appKey, provider, code string) (CallbackResponse, error) {
	query := url.Values{
		"act":    {"callback"},
		"appid":  {appID},
		"appkey": {appKey},
		"type":   {provider},
		"code":   {code},
	}
	var response CallbackResponse
	if err := c.getJSON(ctx, strings.TrimRight(baseURL, "/")+"/connect.php?"+query.Encode(), &response); err != nil {
		return CallbackResponse{}, err
	}
	if response.Code != 0 {
		return CallbackResponse{}, fmt.Errorf("OauthGo 登录未完成(%d): %s", response.Code, messageOr(response.Msg))
	}
	if strings.TrimSpace(response.SocialUID) == "" {
		return CallbackResponse{}, fmt.Errorf("OauthGo 未返回第三方用户标识")
	}
	return response, nil
}

// Providers fetches the enabled login providers from OauthGo.
func (c *Client) Providers(ctx context.Context, baseURL string) ([]Provider, error) {
	var envelope struct {
		Code    int        `json:"code"`
		Message string     `json:"message"`
		Data    []Provider `json:"data"`
	}
	if err := c.getJSON(ctx, strings.TrimRight(baseURL, "/")+"/api/oauth/providers", &envelope); err != nil {
		return nil, err
	}
	if envelope.Code != 0 {
		return nil, fmt.Errorf("OauthGo 返回错误(%d): %s", envelope.Code, messageOr(envelope.Message))
	}
	providers := make([]Provider, 0, len(envelope.Data))
	for _, provider := range envelope.Data {
		name := strings.ToLower(strings.TrimSpace(provider.Name))
		if name == "" {
			continue
		}
		display := strings.TrimSpace(provider.DisplayName)
		if display == "" {
			display = Label(name)
		}
		providers = append(providers, Provider{Name: name, DisplayName: display, Category: provider.Category})
	}
	return providers, nil
}

func (c *Client) getJSON(ctx context.Context, target string, targetValue any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("创建 OauthGo 请求失败")
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "HitokotoGo/oauth")
	response, err := c.http.Do(request)
	if err != nil {
		// url.Error includes the full request URL (and therefore appkey) in its
		// message; strip it so secrets never reach logs or user-facing errors.
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Err != nil {
			err = urlErr.Err
		}
		return fmt.Errorf("请求 OauthGo 失败: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("读取 OauthGo 响应失败")
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("OauthGo 响应过大")
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("OauthGo 返回 HTTP %d", response.StatusCode)
	}
	if err := json.Unmarshal(body, targetValue); err != nil {
		return fmt.Errorf("解析 OauthGo 响应失败")
	}
	return nil
}

func messageOr(message string) string {
	if strings.TrimSpace(message) == "" {
		return "未知错误"
	}
	return strings.TrimSpace(message)
}

var presetProviders = []Provider{
	{Name: "wechat", DisplayName: "微信", Category: "social"},
	{Name: "qq", DisplayName: "QQ", Category: "social"},
	{Name: "weibo", DisplayName: "微博", Category: "social"},
	{Name: "gitee", DisplayName: "Gitee", Category: "social"},
	{Name: "google", DisplayName: "Google", Category: "social"},
	{Name: "github", DisplayName: "GitHub", Category: "social"},
	{Name: "microsoft", DisplayName: "Microsoft", Category: "social"},
	{Name: "discord", DisplayName: "Discord", Category: "social"},
	{Name: "facebook", DisplayName: "Facebook", Category: "social"},
}

var labels = map[string]string{
	"qq":        "QQ",
	"wx":        "微信",
	"wechat":    "微信",
	"alipay":    "支付宝",
	"sina":      "微博",
	"weibo":     "微博",
	"baidu":     "百度",
	"douyin":    "抖音",
	"dingtalk":  "钉钉",
	"gitee":     "Gitee",
	"wework":    "企业微信",
	"github":    "GitHub",
	"gitlab":    "GitLab",
	"google":    "Google",
	"microsoft": "Microsoft",
	"discord":   "Discord",
	"facebook":  "Facebook",
	"apple":     "Apple",
	"oidc":      "OIDC",
	"oauth2":    "OAuth2",
}

func Label(name string) string {
	if label, ok := labels[strings.ToLower(strings.TrimSpace(name))]; ok {
		return label
	}
	return name
}

// PresetProviders returns the common rainbow-login channel list used as a
// fallback when OauthGo's provider discovery endpoint is unreachable.
func PresetProviders() []Provider {
	out := make([]Provider, len(presetProviders))
	copy(out, presetProviders)
	return out
}

// ParseProviderList parses an admin-configured comma/whitespace separated list.
func ParseProviderList(raw string) []Provider {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	seen := make(map[string]struct{}, len(fields))
	result := make([]Provider, 0, len(fields))
	for _, field := range fields {
		name := strings.ToLower(strings.TrimSpace(field))
		if name == "" {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, Provider{Name: name, DisplayName: Label(name)})
	}
	return result
}
