package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"HitokotoGo/internal/auth"
	"HitokotoGo/internal/model"
	"HitokotoGo/internal/oauthgo"
	"HitokotoGo/internal/repository"

	"github.com/gin-gonic/gin"
)

const (
	oauthStateCookie = "hitokotogo_oauth_state"
	oauthCookiePath  = "/api/v1/auth/oauth"
	oauthStateTTL    = 10 * time.Minute
	oauthCacheTTL    = 5 * time.Minute
)

var oauthProviderPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

type oauthStatePayload struct {
	State    string `json:"s"`
	Provider string `json:"p"`
	Next     string `json:"n"`
	Mode     string `json:"m,omitempty"`
	UserID   uint   `json:"u,omitempty"`
	Expires  int64  `json:"e"`
}

func (s *Server) oauthCredentials() (baseURL, appID, appKey string, enabled bool) {
	baseURL = s.settings.String("oauth.base_url")
	appID = s.settings.String("oauth.appid")
	appKey = s.settings.String("oauth.appkey")
	enabled = s.settings.Bool("oauth.enabled") && baseURL != "" && appID != "" && appKey != ""
	return
}

func (s *Server) oauthProviders(c *gin.Context) {
	baseURL, _, _, enabled := s.oauthCredentials()
	if !enabled {
		c.JSON(http.StatusOK, gin.H{"enabled": false, "providers": []oauthgo.Provider{}})
		return
	}
	if configured := oauthgo.ParseProviderList(s.settings.String("oauth.providers")); len(configured) > 0 {
		c.JSON(http.StatusOK, gin.H{"enabled": true, "providers": configured})
		return
	}
	s.oauthMu.Lock()
	if s.oauthCacheKey == baseURL && time.Since(s.oauthCacheAt) < oauthCacheTTL {
		list := append([]oauthgo.Provider(nil), s.oauthCacheList...)
		s.oauthMu.Unlock()
		c.JSON(http.StatusOK, gin.H{"enabled": true, "providers": list})
		return
	}
	s.oauthMu.Unlock()

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	providers, err := s.oauth.Providers(ctx, baseURL)
	s.oauthMu.Lock()
	if err != nil || len(providers) == 0 {
		providers = oauthgo.PresetProviders()
	}
	s.oauthCacheKey = baseURL
	s.oauthCacheAt = time.Now()
	s.oauthCacheList = providers
	list := append([]oauthgo.Provider(nil), providers...)
	s.oauthMu.Unlock()
	c.JSON(http.StatusOK, gin.H{"enabled": true, "providers": list})
}

func (s *Server) oauthStart(c *gin.Context) {
	s.oauthStartMode(c, "login", 0)
}

func (s *Server) oauthBindStart(c *gin.Context) {
	s.oauthStartRequest(c, "bind", currentUserID(c), true)
}

func (s *Server) oauthStartMode(c *gin.Context, mode string, userID uint) {
	s.oauthStartRequest(c, mode, userID, false)
}

func (s *Server) oauthStartRequest(c *gin.Context, mode string, userID uint, returnURL bool) {
	provider := strings.ToLower(strings.TrimSpace(c.Param("provider")))
	if !oauthProviderPattern.MatchString(provider) {
		s.redirectOAuthError(c, "不支持的第三方登录渠道")
		return
	}
	baseURL, appID, appKey, enabled := s.oauthCredentials()
	if !enabled {
		s.redirectOAuthError(c, "第三方登录尚未配置或已关闭")
		return
	}
	redirectURI := s.oauthRedirectURI(c)
	next := safeLocalNext(c.Query("next"))
	stateCookie, err := s.createOAuthStateFor(provider, next, mode, userID)
	if err != nil {
		s.redirectOAuthError(c, "创建登录请求失败，请稍后重试")
		return
	}
	response, err := s.oauth.Login(c.Request.Context(), baseURL, appID, appKey, provider, redirectURI)
	if err != nil {
		s.redirectOAuthError(c, err.Error())
		return
	}
	target, parseErr := url.Parse(response.URL)
	if parseErr != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		s.redirectOAuthError(c, "OauthGo 返回的授权地址无效")
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: oauthStateCookie, Value: stateCookie, Path: oauthCookiePath,
		MaxAge: int(oauthStateTTL.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: requestScheme(c) == "https",
	})
	if returnURL {
		c.JSON(http.StatusOK, gin.H{"url": response.URL})
		return
	}
	c.Redirect(http.StatusFound, response.URL)
}

func (s *Server) oauthCallback(c *gin.Context) {
	cookieValue, err := c.Cookie(oauthStateCookie)
	http.SetCookie(c.Writer, &http.Cookie{
		Name: oauthStateCookie, Value: "", Path: oauthCookiePath, MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: requestScheme(c) == "https",
	})
	if err != nil || strings.TrimSpace(cookieValue) == "" {
		s.redirectOAuthError(c, "登录请求已过期或无效，请重新发起第三方登录")
		return
	}
	pending, err := s.verifyOAuthState(cookieValue)
	if err != nil {
		s.redirectOAuthError(c, "登录请求已过期或无效，请重新发起第三方登录")
		return
	}
	baseURL, appID, appKey, enabled := s.oauthCredentials()
	if !enabled {
		s.redirectOAuthError(c, "第三方登录尚未配置或已关闭")
		return
	}
	count, countErr := s.users.CountUsers(c.Request.Context())
	if countErr != nil {
		s.redirectOAuthError(c, "读取系统状态失败")
		return
	}
	if count == 0 {
		c.Redirect(http.StatusFound, "/setup?oauth_error="+url.QueryEscape("请先创建超级管理员账户后再使用第三方登录"))
		return
	}
	provider := pending.Provider
	if callbackType := strings.ToLower(strings.TrimSpace(c.Query("type"))); callbackType != "" && oauthProviderPattern.MatchString(callbackType) {
		provider = callbackType
	}
	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		s.redirectOAuthError(c, "第三方登录未返回授权码，可能已取消授权")
		return
	}
	userInfo, err := s.oauth.Callback(c.Request.Context(), baseURL, appID, appKey, provider, code)
	if err != nil {
		s.redirectOAuthError(c, err.Error())
		return
	}
	if resolved := strings.ToLower(strings.TrimSpace(userInfo.Type)); resolved != "" && oauthProviderPattern.MatchString(resolved) {
		// Prefer the channel returned by OauthGo so identities stay stable
		// across provider aliases configured by the administrator.
		provider = resolved
	}
	identity := auth.OAuthIdentity{Provider: provider, SocialUID: userInfo.SocialUID, Nickname: userInfo.Nickname, Avatar: userInfo.FaceImg}
	if pending.Mode == "bind" {
		if pending.UserID == 0 {
			s.redirectOAuthError(c, "绑定请求无效，请重试")
			return
		}
		if err := s.users.BindOAuthAccount(c.Request.Context(), &model.OAuthAccount{
			UserID: pending.UserID, Provider: provider, SocialUID: strings.TrimSpace(userInfo.SocialUID),
			Nickname: userInfo.Nickname, Avatar: userInfo.FaceImg,
		}); err != nil {
			if repository.IsConflict(err) {
				s.redirectOAuthError(c, "该平台已绑定账号，或此第三方账号已被其他用户绑定")
			} else {
				s.redirectOAuthError(c, "绑定失败，请稍后重试")
			}
			return
		}
		target := pending.Next
		separator := "?"
		if strings.Contains(target, "?") {
			separator = "&"
		}
		c.Redirect(http.StatusFound, target+separator+"oauth_success="+url.QueryEscape("第三方账号绑定成功"))
		return
	}
	session, err := s.auth.LoginOAuth(c.Request.Context(), identity)
	if err != nil {
		if errors.Is(err, auth.ErrSetupRequired) {
			c.Redirect(http.StatusFound, "/setup")
			return
		}
		s.redirectOAuthError(c, "创建本地账户失败，请稍后再试")
		return
	}
	fragment := "#token=" + url.QueryEscape(session.Token) + "&next=" + url.QueryEscape(pending.Next)
	c.Redirect(http.StatusFound, "/oauth/callback"+fragment)
}

func (s *Server) oauthAccounts(c *gin.Context) {
	accounts, err := s.users.OAuthAccountsByUserID(c.Request.Context(), currentUserID(c))
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "读取第三方绑定失败")
		return
	}
	if accounts == nil {
		accounts = []model.OAuthAccount{}
	}
	c.JSON(http.StatusOK, gin.H{"data": accounts})
}

func (s *Server) oauthUnbind(c *gin.Context) {
	provider := strings.ToLower(strings.TrimSpace(c.Param("provider")))
	if !oauthProviderPattern.MatchString(provider) {
		abortError(c, http.StatusBadRequest, "invalid_provider", "第三方平台无效")
		return
	}
	if err := s.users.DeleteOAuthAccount(c.Request.Context(), currentUserID(c), provider); err != nil {
		if errors.Is(err, repository.ErrLastLoginMethod) {
			abortError(c, http.StatusConflict, "last_login_method", "请先绑定其他平台，再解绑此账号")
			return
		}
		abortError(c, http.StatusInternalServerError, "internal_error", "解绑第三方账号失败")
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) redirectOAuthError(c *gin.Context, message string) {
	runes := []rune(strings.TrimSpace(message))
	if len(runes) > 180 {
		message = string(runes[:180])
	}
	if message == "" {
		message = "第三方登录失败"
	}
	c.Redirect(http.StatusFound, "/login?oauth_error="+url.QueryEscape(message))
}

func (s *Server) oauthRedirectURI(c *gin.Context) string {
	if configured := strings.TrimSpace(s.settings.String("oauth.redirect_uri")); configured != "" {
		return configured
	}
	if siteURL := strings.TrimRight(strings.TrimSpace(s.settings.String("site.url")), "/"); siteURL != "" {
		return siteURL + "/api/v1/auth/oauth/callback"
	}
	return requestOrigin(c) + "/api/v1/auth/oauth/callback"
}

func requestOrigin(c *gin.Context) string {
	return requestScheme(c) + "://" + c.Request.Host
}

func requestScheme(c *gin.Context) string {
	if forwarded := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); forwarded != "" {
		proto := strings.ToLower(strings.TrimSpace(strings.Split(forwarded, ",")[0]))
		if proto == "http" || proto == "https" {
			return proto
		}
	}
	if c.Request.TLS != nil {
		return "https"
	}
	if strings.EqualFold(c.GetHeader("X-Forwarded-Ssl"), "on") {
		return "https"
	}
	return "http"
}

func (s *Server) createOAuthState(provider, next string) (string, error) {
	return s.createOAuthStateFor(provider, next, "login", 0)
}

func (s *Server) createOAuthStateFor(provider, next, mode string, userID uint) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	payload, err := json.Marshal(oauthStatePayload{
		State: hex.EncodeToString(random), Provider: provider, Next: next, Mode: mode, UserID: userID,
		Expires: time.Now().Add(oauthStateTTL).Unix(),
	})
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, s.cfg.JWT.Secret)
	_, _ = mac.Write([]byte(encoded))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + signature, nil
}

func (s *Server) verifyOAuthState(raw string) (oauthStatePayload, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return oauthStatePayload{}, fmt.Errorf("invalid state format")
	}
	mac := hmac.New(sha256.New, s.cfg.JWT.Secret)
	_, _ = mac.Write([]byte(parts[0]))
	expected := mac.Sum(nil)
	provided, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(expected, provided) {
		return oauthStatePayload{}, fmt.Errorf("invalid state signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return oauthStatePayload{}, err
	}
	var state oauthStatePayload
	if err := json.Unmarshal(payload, &state); err != nil {
		return oauthStatePayload{}, err
	}
	if state.State == "" || state.Provider == "" || time.Now().Unix() > state.Expires {
		return oauthStatePayload{}, fmt.Errorf("expired state")
	}
	return state, nil
}

func safeLocalNext(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") ||
		strings.ContainsAny(value, "\\\r\n") {
		return "/"
	}
	return value
}
