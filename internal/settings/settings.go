package settings

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"HitokotoGo/internal/config"
	"HitokotoGo/internal/repository"
)

const (
	TypeString   = "string"
	TypeTextarea = "textarea"
	TypeSecret   = "secret"
	TypeInt      = "int"
	TypeBool     = "bool"
	TypeDuration = "duration"
)

// Field is the JSON representation of one setting shown in the admin panel.
type Field struct {
	Key         string `json:"key"`
	Group       string `json:"group"`
	GroupLabel  string `json:"group_label"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Value       string `json:"value"`
	Default     string `json:"default"`
	Sensitive   bool   `json:"sensitive"`
	ReadOnly    bool   `json:"readonly"`
}

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

type spec struct {
	key         string
	group       string
	label       string
	description string
	typ         string
	def         string
	sensitive   bool
	readonly    bool
	normalize   func(string) (string, error)
	dynamic     func(config.Config) string
}

var groupLabels = map[string]string{
	"site":   "站点与账户",
	"home":   "首页展示",
	"quotes": "句子数据",
	"api":    "API 与密钥",
	"oauth":  "第三方登录（OauthGo）",
	"system": "系统环境（只读）",
}

type Service struct {
	cfg    config.Config
	repo   *repository.Settings
	mu     sync.RWMutex
	specs  []spec
	byKey  map[string]spec
	values map[string]string
}

func New(cfg config.Config, repo *repository.Settings) *Service {
	service := &Service{
		cfg:    cfg,
		repo:   repo,
		values: make(map[string]string),
	}
	service.specs = buildSpecs(cfg)
	service.byKey = make(map[string]spec, len(service.specs))
	for _, item := range service.specs {
		service.byKey[item.key] = item
		if !item.readonly {
			service.values[item.key] = item.def
		}
	}
	return service
}

// Load overlays persisted database settings on top of environment defaults.
func (s *Service) Load(ctx context.Context) error {
	stored, err := s.repo.All(ctx)
	if err != nil {
		return fmt.Errorf("读取系统设置失败: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.specs {
		if item.readonly {
			continue
		}
		s.values[item.key] = item.def
		if raw, ok := stored[item.key]; ok {
			if normalized, err := item.normalize(raw); err == nil {
				s.values[item.key] = normalized
			}
		}
	}
	return nil
}

func (s *Service) Get(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if value, ok := s.values[key]; ok {
		return value
	}
	if item, ok := s.byKey[key]; ok && item.dynamic != nil {
		return item.dynamic(s.cfg)
	}
	return ""
}

func (s *Service) String(key string) string { return s.Get(key) }

func (s *Service) Bool(key string) bool {
	value, _ := strconv.ParseBool(s.Get(key))
	return value
}

func (s *Service) Int(key string) int {
	value, err := strconv.Atoi(s.Get(key))
	if err != nil {
		return 0
	}
	return value
}

func (s *Service) Duration(key string) time.Duration {
	value, err := time.ParseDuration(s.Get(key))
	if err != nil {
		return 0
	}
	return value
}

// Snapshot returns every editable and read-only setting in registry order.
func (s *Service) Snapshot() []Field {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fields := make([]Field, 0, len(s.specs))
	for _, item := range s.specs {
		value := ""
		if item.readonly {
			if item.dynamic != nil {
				value = item.dynamic(s.cfg)
			}
		} else if current, ok := s.values[item.key]; ok {
			value = current
		} else {
			value = item.def
		}
		fields = append(fields, Field{
			Key: item.key, Group: item.group, GroupLabel: groupLabels[item.group],
			Label: item.label, Description: item.description, Type: item.typ,
			Value: value, Default: item.def, Sensitive: item.sensitive, ReadOnly: item.readonly,
		})
	}
	return fields
}

func (s *Service) Update(ctx context.Context, updates map[string]string) error {
	normalized := make(map[string]string, len(updates))
	for key, raw := range updates {
		item, ok := s.byKey[key]
		if !ok {
			return &ValidationError{Message: fmt.Sprintf("未知设置项: %s", key)}
		}
		if item.readonly {
			continue
		}
		value, err := item.normalize(raw)
		if err != nil {
			return &ValidationError{Message: fmt.Sprintf("%s: %v", item.label, err)}
		}
		normalized[key] = value
	}
	if len(normalized) == 0 {
		return nil
	}
	if err := s.repo.Upsert(ctx, normalized); err != nil {
		return err
	}
	s.mu.Lock()
	for key, value := range normalized {
		s.values[key] = value
	}
	s.mu.Unlock()
	return nil
}

func defaultSpecs(cfg config.Config) []spec {
	return []spec{
		{
			key: "site.name", group: "site", label: "站点名称",
			description: "显示在页面标题与客户端配置中的应用名称", typ: TypeString, def: cfg.SiteName,
			normalize: func(raw string) (string, error) {
				value := strings.TrimSpace(raw)
				if value == "" {
					return "", fmt.Errorf("不能为空")
				}
				if utf8.RuneCountInString(value) > 64 {
					return "", fmt.Errorf("不能超过 64 个字符")
				}
				return value, nil
			},
		},
		{
			key: "site.url", group: "site", label: "站点地址",
			description: "例如 https://example.com，用于生成第三方登录回调地址；留空时根据当前请求自动推导", typ: TypeString, def: cfg.SiteURL,
			normalize: optionalURL(true),
		},
		{
			key: "auth.allow_register", group: "site", label: "开放注册",
			description: "关闭后禁止通过邮箱注册新账户（超级管理员仍可通过第三方登录等方式登录）", typ: TypeBool, def: strconv.FormatBool(cfg.AllowRegistration),
			normalize: normalizeBool,
		},
		{
			key: "auth.jwt_ttl", group: "site", label: "登录令牌有效期",
			description: "新签发 JWT 的有效期，支持 30m、24h 等格式，已签发令牌不受影响", typ: TypeDuration, def: formatDuration(cfg.JWT.TTL),
			normalize: normalizePositiveDuration,
		},
		{
			key: "home.refresh_interval", group: "home", label: "首页刷新间隔（毫秒）",
			description: "首页自动切换句子的最小间隔，范围 1～2147483647 毫秒", typ: TypeInt, def: strconv.Itoa(cfg.RefreshMillis),
			normalize: normalizeInt(1, 2147483647),
		},
		{
			key: "home.background_refresh", group: "home", label: "刷新句子时更换背景图",
			description: "开启后每次切换句子都会重新加载背景图", typ: TypeBool, def: strconv.FormatBool(cfg.BackgroundRefresh),
			normalize: normalizeBool,
		},
		{
			key: "home.background_api", group: "home", label: "背景图接口",
			description: "返回随机背景图地址的接口 URL", typ: TypeString, def: cfg.BackgroundAPI,
			normalize: func(raw string) (string, error) {
				value := strings.TrimSpace(raw)
				if value == "" {
					return "", fmt.Errorf("不能为空")
				}
				if len(value) > 2048 {
					return "", fmt.Errorf("地址过长")
				}
				return value, nil
			},
		},
		{
			key: "quotes.sentences_url", group: "quotes", label: "句子包源地址",
			description: "句子包下载根地址，修改后可点击“立即同步句子包”生效", typ: TypeString, def: cfg.SentencesURL,
			normalize: requiredURL(false),
		},
		{
			key: "quotes.auto_update", group: "quotes", label: "自动检查句子包更新",
			description: "按下方周期在后台检查并同步句子包", typ: TypeBool, def: strconv.FormatBool(cfg.AutoUpdate),
			normalize: normalizeBool,
		},
		{
			key: "quotes.update_interval", group: "quotes", label: "句子包检查周期",
			description: "支持 30m、1h、24h 等格式，必须大于 0", typ: TypeDuration, def: formatDuration(cfg.UpdateEvery),
			normalize: normalizePositiveDuration,
		},
		{
			key: "api.require_key", group: "api", label: "句子接口强制要求 API Key",
			description: "开启后 /v2 与 /api/v1/quote 必须携带有效 key；关闭时可选携带 key 以优先返回该用户收藏的句子", typ: TypeBool, def: strconv.FormatBool(cfg.APIKeyRequired),
			normalize: normalizeBool,
		},
		{
			key: "oauth.enabled", group: "oauth", label: "启用第三方登录",
			description: "开启后在登录页展示 OauthGo 聚合登录入口", typ: TypeBool, def: strconv.FormatBool(cfg.OAuth.Enabled),
			normalize: normalizeBool,
		},
		{
			key: "oauth.base_url", group: "oauth", label: "OauthGo 服务地址",
			description: "OauthGo 部署地址，例如 https://o.1v.fit", typ: TypeString, def: cfg.OAuth.BaseURL,
			normalize: requiredURL(true),
		},
		{
			key: "oauth.appid", group: "oauth", label: "应用 AppID",
			description: "在 OauthGo 应用管理中创建应用后获得", typ: TypeString, def: cfg.OAuth.AppID,
			normalize: func(raw string) (string, error) {
				value := strings.TrimSpace(raw)
				if utf8.RuneCountInString(value) > 128 {
					return "", fmt.Errorf("不能超过 128 个字符")
				}
				return value, nil
			},
		},
		{
			key: "oauth.appkey", group: "oauth", label: "应用 AppKey",
			description: "OauthGo 应用密钥，仅保存在服务端并仅向超级管理员展示", typ: TypeSecret, def: cfg.OAuth.AppKey, sensitive: true,
			normalize: func(raw string) (string, error) {
				value := strings.TrimSpace(raw)
				if utf8.RuneCountInString(value) > 256 {
					return "", fmt.Errorf("不能超过 256 个字符")
				}
				return value, nil
			},
		},
		{
			key: "oauth.providers", group: "oauth", label: "登录渠道列表",
			description: "逗号或换行分隔的渠道标识（如 qq,wx,alipay,gitee）；留空时自动从 OauthGo 获取已启用渠道", typ: TypeTextarea, def: cfg.OAuth.Providers,
			normalize: func(raw string) (string, error) {
				value := strings.TrimSpace(raw)
				if utf8.RuneCountInString(value) > 1024 {
					return "", fmt.Errorf("不能超过 1024 个字符")
				}
				return cleanProviderList(value), nil
			},
		},
		{
			key: "oauth.redirect_uri", group: "oauth", label: "第三方登录回调地址",
			description: "完整回调地址（如 https://example.com/api/v1/auth/oauth/callback），须加入 OauthGo 应用白名单；留空时根据站点地址或当前请求自动生成", typ: TypeString, def: cfg.OAuth.RedirectURI,
			normalize: optionalURL(false),
		},
		{
			key: "system.environment", group: "system", label: "运行环境", typ: TypeString, readonly: true,
			description: "由环境变量 APP_ENV 决定，修改后需重启服务",
			dynamic:     func(cfg config.Config) string { return cfg.Environment },
		},
		{
			key: "system.listen", group: "system", label: "监听地址", typ: TypeString, readonly: true,
			description: "由环境变量 HOST / PORT 决定，修改后需重启服务",
			dynamic:     func(cfg config.Config) string { return cfg.Address() },
		},
		{
			key: "system.database_driver", group: "system", label: "数据库驱动", typ: TypeString, readonly: true,
			description: "由环境变量 DATABASE_DRIVER 决定，修改后需重启服务",
			dynamic:     func(cfg config.Config) string { return cfg.Database.Driver },
		},
		{
			key: "system.data_dir", group: "system", label: "数据目录", typ: TypeString, readonly: true,
			description: "由环境变量 DATA_DIR 决定，修改后需重启服务",
			dynamic:     func(cfg config.Config) string { return cfg.DataDir },
		},
		{
			key: "system.jwt_issuer", group: "system", label: "JWT 签发者", typ: TypeString, readonly: true,
			description: "由环境变量 JWT_ISSUER 决定，修改后需重启服务",
			dynamic:     func(cfg config.Config) string { return cfg.JWT.Issuer },
		},
		{
			key: "system.jwt_secret", group: "system", label: "JWT 密钥", typ: TypeString, readonly: true,
			description: "由环境变量 JWT_SECRET 配置，出于安全考虑不在后台展示",
			dynamic:     func(cfg config.Config) string { return "已配置（仅通过环境变量修改）" },
		},
	}
}

func buildSpecs(cfg config.Config) []spec { return defaultSpecs(cfg) }

func normalizeBool(raw string) (string, error) {
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("必须是布尔值（true/false）")
	}
	return strconv.FormatBool(value), nil
}

func normalizeInt(min, max int) func(string) (string, error) {
	return func(raw string) (string, error) {
		value, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return "", fmt.Errorf("必须是整数")
		}
		if value < min || value > max {
			return "", fmt.Errorf("必须在 %d～%d 之间", min, max)
		}
		return strconv.Itoa(value), nil
	}
}

func normalizePositiveDuration(raw string) (string, error) {
	value, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("必须是合法的时间间隔（如 24h、30m）")
	}
	if value <= 0 {
		return "", fmt.Errorf("必须大于 0")
	}
	return formatDuration(value), nil
}

func requiredURL(allowSlashTrimming bool) func(string) (string, error) {
	return func(raw string) (string, error) {
		value := strings.TrimSpace(raw)
		if value == "" {
			return "", fmt.Errorf("不能为空")
		}
		if err := validateHTTPURL(value); err != nil {
			return "", err
		}
		if allowSlashTrimming {
			value = strings.TrimRight(value, "/")
		}
		return value, nil
	}
}

func optionalURL(trimSlash bool) func(string) (string, error) {
	return func(raw string) (string, error) {
		value := strings.TrimSpace(raw)
		if value == "" {
			return "", nil
		}
		if err := validateHTTPURL(value); err != nil {
			return "", err
		}
		if trimSlash {
			value = strings.TrimRight(value, "/")
		}
		return value, nil
	}
}

func validateHTTPURL(value string) error {
	if len(value) > 2048 {
		return fmt.Errorf("地址过长")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("必须是 http:// 或 https:// 开头的完整地址")
	}
	return nil
}

func formatDuration(value time.Duration) string {
	if value <= 0 {
		return value.String()
	}
	if value%time.Hour == 0 {
		return fmt.Sprintf("%dh", int(value/time.Hour))
	}
	if value%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(value/time.Minute))
	}
	if value%time.Second == 0 {
		return fmt.Sprintf("%ds", int(value/time.Second))
	}
	return value.String()
}

func cleanProviderList(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	seen := make(map[string]struct{}, len(fields))
	cleaned := make([]string, 0, len(fields))
	for _, field := range fields {
		name := strings.ToLower(strings.TrimSpace(field))
		if name == "" {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}
		cleaned = append(cleaned, name)
	}
	return strings.Join(cleaned, ",")
}
