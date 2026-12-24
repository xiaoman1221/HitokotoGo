package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"HitokotoGo/internal/auth"
	"HitokotoGo/internal/config"
	"HitokotoGo/internal/database"
	"HitokotoGo/internal/metrics"
	"HitokotoGo/internal/quote"
	"HitokotoGo/internal/repository"
	"HitokotoGo/internal/settings"

	"github.com/gin-gonic/gin"
)

func writeTestData(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newTestServer(t *testing.T) (*Server, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	writeTestData(t, dataDir, "version.json", `{"bundle_version":"test-1","updated_at":1,"categories":{"path":"categories.json"},"sentences":[{"path":"sentences/a.json"}]}`)
	writeTestData(t, dataDir, "categories.json", `[{"id":1,"name":"动画","desc":"Anime","key":"a"}]`)
	writeTestData(t, dataDir, "sentences/a.json", `[{"id":1,"uuid":"a4","hitokoto":"四字短句","type":"a","from":"测试","length":4},{"id":2,"uuid":"a8","hitokoto":"这是八个字的句子","type":"a","from":"测试","length":8}]`)
	writeTestData(t, root, "frontend/index.html", `<div id="root">react shell</div>`)
	writeTestData(t, root, "frontend/openapi.yaml", "openapi: 3.1.0")
	writeTestData(t, root, "frontend/assets/app.js", "console.log('ok')")
	quotes := quote.NewStore(dataDir)
	if err := quotes.Reload(); err != nil {
		t.Fatal(err)
	}
	allowRegister := true
	cfg := config.Config{
		Environment:   "test",
		DataDir:       dataDir,
		SiteName:      "HitokotoGo",
		SentencesURL:  "https://sentences.test",
		AutoUpdate:    true,
		UpdateEvery:   time.Hour,
		RefreshMillis: 5000, BackgroundAPI: "https://bg.test", BackgroundRefresh: true,
		AllowRegistration: allowRegister,
		Database:          config.Database{Driver: "sqlite", DSN: filepath.Join(root, "test.db")},
		JWT:               config.JWT{Secret: []byte("0123456789abcdef0123456789abcdef"), Issuer: "test", TTL: time.Hour},
		OAuth:             config.OAuth{Enabled: true, BaseURL: "https://oauth.test"},
	}
	db, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	users := repository.NewUsers(db)
	tokens := auth.NewTokens(cfg.JWT)
	settingsService := settings.New(cfg, repository.NewSettings(db))
	if err := settingsService.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	updater := quote.NewUpdater(dataDir, cfg.SentencesURL)
	server := New(cfg, quotes, users, auth.NewService(users, tokens), tokens, metrics.New(), os.DirFS(filepath.Join(root, "frontend")), settingsService, updater)
	return server, server.Router()
}

func testRouter(t *testing.T) *gin.Engine {
	t.Helper()
	_, router := newTestServer(t)
	return router
}

func call(router http.Handler, method, path string, body any, token string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	router.ServeHTTP(recorder, request)
	return recorder
}

func setupAdmin(t *testing.T, router http.Handler) auth.Session {
	t.Helper()
	response := call(router, http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "root_admin", "email": "root@example.com", "password": "root-password-42",
	}, "")
	if response.Code != http.StatusCreated {
		t.Fatalf("setup = %d %s", response.Code, response.Body.String())
	}
	var session auth.Session
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	return session
}

func registerUser(t *testing.T, router http.Handler, username, email string) auth.Session {
	t.Helper()
	response := call(router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"username": username, "email": email, "password": "correct-horse-42",
	}, "")
	if response.Code != http.StatusCreated {
		t.Fatalf("register = %d %s", response.Code, response.Body.String())
	}
	var session auth.Session
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	return session
}

func updateSettings(t *testing.T, router http.Handler, token string, values map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return call(router, http.MethodPut, "/api/v1/admin/settings", map[string]any{"values": values}, token)
}

func TestPublicQuoteStatsAndEncodings(t *testing.T) {
	router := testRouter(t)
	response := call(router, http.MethodGet, "/v2?c=a&min_length=4&max_length=4", nil, "")
	if response.Code != http.StatusOK {
		t.Fatalf("quote status = %d, body = %s", response.Code, response.Body.String())
	}
	var sentence quote.Sentence
	if err := json.Unmarshal(response.Body.Bytes(), &sentence); err != nil {
		t.Fatal(err)
	}
	if sentence.UUID != "a4" || sentence.Type != "a" {
		t.Fatalf("unexpected sentence: %+v", sentence)
	}

	response = call(router, http.MethodGet, "/v2?min_length=10&max_length=5", nil, "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid range status = %d", response.Code)
	}
	var official map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &official); err != nil {
		t.Fatal(err)
	}
	if official["status"] != float64(400) {
		t.Fatalf("official error = %v", official)
	}

	response = call(router, http.MethodGet, "/v2?encode=text&charset=gbk", nil, "")
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "text/plain; charset=gbk" {
		t.Fatalf("gbk response: %d %q", response.Code, response.Header().Get("Content-Type"))
	}
	response = call(router, http.MethodGet, "/v2?encode=js&select=%23missing", nil, "")
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("if(dom){dom.innerText=hitokoto;}")) {
		t.Fatalf("safe js response: %s", response.Body.String())
	}
	response = call(router, http.MethodGet, "/v2?callback=audit.cb", nil, "")
	if response.Code != http.StatusOK || !bytes.HasPrefix(response.Body.Bytes(), []byte(";audit.cb(\"")) {
		t.Fatalf("jsonp response: %s", response.Body.String())
	}

	response = call(router, http.MethodGet, "/api/v1/stats", nil, "")
	if response.Code != http.StatusOK {
		t.Fatalf("stats status = %d", response.Code)
	}
	var stats statsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Total != 2 || stats.BundleVersion != "test-1" || stats.TotalQueries != 5 || len(stats.RequestSeries) != 15 {
		t.Fatalf("stats = %+v", stats)
	}
	if latest := stats.RequestSeries[len(stats.RequestSeries)-1]; latest.Requests != 5 {
		t.Fatalf("latest trend point = %+v", latest)
	}
	if response := call(router, http.MethodGet, "/healthz", nil, ""); response.Code != http.StatusOK {
		t.Fatalf("health status = %d", response.Code)
	}
	if response := call(router, http.MethodPost, "/not-api", nil, ""); response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("SPA fallback method status = %d", response.Code)
	}
	if response := call(router, http.MethodGet, "/api/v1/unknown", nil, ""); response.Code != http.StatusNotFound {
		t.Fatalf("unknown API status = %d", response.Code)
	}
	spa := call(router, http.MethodGet, "/stats", nil, "")
	if spa.Code != http.StatusOK || !bytes.Contains(spa.Body.Bytes(), []byte(`id="root"`)) {
		t.Fatalf("SPA fallback = %d %s", spa.Code, spa.Body.String())
	}
	if asset := call(router, http.MethodGet, "/assets/app.js", nil, ""); asset.Code != http.StatusOK || asset.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("built asset = %d %q", asset.Code, asset.Header().Get("Cache-Control"))
	}
	clientConfig := call(router, http.MethodGet, "/api/v1/client-config?uuid=a4", nil, "")
	var runtimeConfig runtimeConfigResponse
	if err := json.Unmarshal(clientConfig.Body.Bytes(), &runtimeConfig); err != nil {
		t.Fatal(err)
	}
	if clientConfig.Code != http.StatusOK || runtimeConfig.RefreshInterval != 5000 || !runtimeConfig.NoRefresh || runtimeConfig.InitialSentence == nil || runtimeConfig.InitialSentence.UUID != "a4" {
		t.Fatalf("client config = %d %+v", clientConfig.Code, runtimeConfig)
	}
	legacyStats := call(router, http.MethodGet, "/stats/data", nil, "")
	if legacyStats.Code != http.StatusOK || !bytes.Contains(legacyStats.Body.Bytes(), []byte(`"total":2`)) || !bytes.Contains(legacyStats.Body.Bytes(), []byte(`"load_1"`)) {
		t.Fatalf("legacy stats = %d %s", legacyStats.Code, legacyStats.Body.String())
	}
}

func TestSetupSuperAdminRegisterJWTAndFavoritesFlow(t *testing.T) {
	router := testRouter(t)

	status := call(router, http.MethodGet, "/api/v1/setup/status", nil, "")
	if status.Code != http.StatusOK || !bytes.Contains(status.Body.Bytes(), []byte(`"setup_required":true`)) {
		t.Fatalf("initial setup status = %d %s", status.Code, status.Body.String())
	}
	earlyRegister := call(router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"username": "reader_1", "email": "reader@example.com", "password": "correct-horse-42",
	}, "")
	if earlyRegister.Code != http.StatusConflict || !bytes.Contains(earlyRegister.Body.Bytes(), []byte(`"setup_required"`)) {
		t.Fatalf("register before setup = %d %s", earlyRegister.Code, earlyRegister.Body.String())
	}

	admin := setupAdmin(t, router)
	if admin.Token == "" || admin.User.Role != "super_admin" {
		t.Fatalf("setup session = %+v", admin)
	}
	repeatedSetup := call(router, http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "second", "email": "second@example.com", "password": "correct-horse-42",
	}, "")
	if repeatedSetup.Code != http.StatusConflict {
		t.Fatalf("repeated setup = %d %s", repeatedSetup.Code, repeatedSetup.Body.String())
	}
	status = call(router, http.MethodGet, "/api/v1/setup/status", nil, "")
	if !bytes.Contains(status.Body.Bytes(), []byte(`"setup_required":false`)) {
		t.Fatalf("post-setup status = %s", status.Body.String())
	}

	register := call(router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"username": "reader_1", "email": "Reader@Example.com", "password": "correct-horse-42",
	}, "")
	if register.Code != http.StatusCreated {
		t.Fatalf("register = %d %s", register.Code, register.Body.String())
	}
	var session auth.Session
	if err := json.Unmarshal(register.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.Token == "" || session.User.Email != "reader@example.com" || session.User.Role != "user" {
		t.Fatalf("session = %+v", session)
	}
	if duplicate := call(router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"username": "reader_2", "email": "reader@example.com", "password": "correct-horse-42",
	}, ""); duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate register = %d", duplicate.Code)
	}
	if wrong := call(router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": "reader@example.com", "password": "not-the-password",
	}, ""); wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d", wrong.Code)
	}
	if login := call(router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": "reader@example.com", "password": "correct-horse-42",
	}, ""); login.Code != http.StatusOK {
		t.Fatalf("login = %d", login.Code)
	}

	if unauthorized := call(router, http.MethodGet, "/api/v1/favorites", nil, ""); unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized favorites = %d", unauthorized.Code)
	}
	if tampered := call(router, http.MethodGet, "/api/v1/favorites", nil, session.Token+"x"); tampered.Code != http.StatusUnauthorized {
		t.Fatalf("tampered token = %d", tampered.Code)
	}
	if missing := call(router, http.MethodPost, "/api/v1/favorites", map[string]string{"uuid": "missing"}, session.Token); missing.Code != http.StatusNotFound {
		t.Fatalf("missing sentence favorite = %d", missing.Code)
	}
	if added := call(router, http.MethodPost, "/api/v1/favorites", map[string]string{"uuid": "a4"}, session.Token); added.Code != http.StatusCreated {
		t.Fatalf("add favorite = %d %s", added.Code, added.Body.String())
	}
	if repeated := call(router, http.MethodPost, "/api/v1/favorites", map[string]string{"uuid": "a4"}, session.Token); repeated.Code != http.StatusOK {
		t.Fatalf("repeat favorite = %d %s", repeated.Code, repeated.Body.String())
	}
	list := call(router, http.MethodGet, "/api/v1/favorites", nil, session.Token)
	if list.Code != http.StatusOK || !bytes.Contains(list.Body.Bytes(), []byte(`"uuid":"a4"`)) || !bytes.Contains(list.Body.Bytes(), []byte(`"hitokoto":"四字短句"`)) {
		t.Fatalf("favorite list = %d %s", list.Code, list.Body.String())
	}
	if removed := call(router, http.MethodDelete, "/api/v1/favorites/a4", nil, session.Token); removed.Code != http.StatusNoContent {
		t.Fatalf("remove favorite = %d", removed.Code)
	}
	if missingAgain := call(router, http.MethodDelete, "/api/v1/favorites/a4", nil, session.Token); missingAgain.Code != http.StatusNotFound {
		t.Fatalf("remove favorite again = %d", missingAgain.Code)
	}
	if me := call(router, http.MethodGet, "/api/v1/auth/me", nil, session.Token); me.Code != http.StatusOK || !bytes.Contains(me.Body.Bytes(), []byte(`"username":"reader_1"`)) || !bytes.Contains(me.Body.Bytes(), []byte(`"role":"user"`)) {
		t.Fatalf("me = %d %s", me.Code, me.Body.String())
	}

	// Admin endpoints require the super administrator role.
	if forbidden := call(router, http.MethodGet, "/api/v1/admin/settings", nil, session.Token); forbidden.Code != http.StatusForbidden {
		t.Fatalf("non-admin settings = %d %s", forbidden.Code, forbidden.Body.String())
	}
	adminSettings := call(router, http.MethodGet, "/api/v1/admin/settings", nil, admin.Token)
	if adminSettings.Code != http.StatusOK || !bytes.Contains(adminSettings.Body.Bytes(), []byte(`"key":"site.name"`)) || !bytes.Contains(adminSettings.Body.Bytes(), []byte(`"key":"oauth.appkey"`)) {
		t.Fatalf("admin settings = %d %s", adminSettings.Code, adminSettings.Body.String())
	}
	adminUsers := call(router, http.MethodGet, "/api/v1/admin/users", nil, admin.Token)
	if adminUsers.Code != http.StatusOK || !bytes.Contains(adminUsers.Body.Bytes(), []byte(`"role":"super_admin"`)) {
		t.Fatalf("admin users = %d %s", adminUsers.Code, adminUsers.Body.String())
	}
}

func TestAdminSettingsApplyAtRuntime(t *testing.T) {
	router := testRouter(t)
	admin := setupAdmin(t, router)

	update := updateSettings(t, router, admin.Token, map[string]any{
		"site.name":               "My Hitokoto",
		"home.refresh_interval":   "7500",
		"home.background_refresh": false,
		"home.background_api":     "https://bg.example/random",
		"auth.allow_register":     false,
		"auth.jwt_ttl":            "30m",
		"api.require_key":         true,
		"system.listen":           "ignored:1234",
	})
	if update.Code != http.StatusOK || !bytes.Contains(update.Body.Bytes(), []byte(`"value":"My Hitokoto"`)) {
		t.Fatalf("update settings = %d %s", update.Code, update.Body.String())
	}
	clientConfig := call(router, http.MethodGet, "/api/v1/client-config", nil, "")
	var runtimeConfig runtimeConfigResponse
	if err := json.Unmarshal(clientConfig.Body.Bytes(), &runtimeConfig); err != nil {
		t.Fatal(err)
	}
	if runtimeConfig.SiteName != "My Hitokoto" || runtimeConfig.RefreshInterval != 7500 || runtimeConfig.BackgroundRefresh || runtimeConfig.BackgroundAPI != "https://bg.example/random" {
		t.Fatalf("runtime config after update = %+v", runtimeConfig)
	}
	if disabled := call(router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"username": "blocked", "email": "blocked@example.com", "password": "correct-horse-42",
	}, ""); disabled.Code != http.StatusForbidden || !bytes.Contains(disabled.Body.Bytes(), []byte(`"registration_disabled"`)) {
		t.Fatalf("registration disabled = %d %s", disabled.Code, disabled.Body.String())
	}
	if invalid := updateSettings(t, router, admin.Token, map[string]any{"home.refresh_interval": "abc"}); invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid setting = %d %s", invalid.Code, invalid.Body.String())
	}
	if unknown := updateSettings(t, router, admin.Token, map[string]any{"unknown.key": "x"}); unknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown setting = %d %s", unknown.Code, unknown.Body.String())
	}
	if required := call(router, http.MethodGet, "/v2", nil, ""); required.Code != http.StatusUnauthorized {
		t.Fatalf("required key missing = %d %s", required.Code, required.Body.String())
	}
	// Re-enable registration and disable required API key for later flows.
	if ok := updateSettings(t, router, admin.Token, map[string]any{"auth.allow_register": true, "api.require_key": false}); ok.Code != http.StatusOK {
		t.Fatalf("restore settings = %d %s", ok.Code, ok.Body.String())
	}
	current := call(router, http.MethodGet, "/api/v1/admin/settings", nil, admin.Token)
	var settingsPayload struct {
		Data struct {
			Settings []settings.Field `json:"settings"`
		} `json:"data"`
	}
	if err := json.Unmarshal(current.Body.Bytes(), &settingsPayload); err != nil {
		t.Fatal(err)
	}
	for _, field := range settingsPayload.Data.Settings {
		if field.Key == "system.listen" && field.Value == "ignored:1234" {
			t.Fatal("readonly setting should not be changed")
		}
	}
}

func TestAdminSyncQuotesReloadsRuntimeBundle(t *testing.T) {
	bundle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/version.json":
			_, _ = w.Write([]byte(`{"bundle_version":"test-2","updated_at":2,"categories":{"path":"categories.json"},"sentences":[{"path":"sentences/a.json"}]}`))
		case "/categories.json":
			_, _ = w.Write([]byte(`[{"id":1,"name":"动画","desc":"Anime","key":"a"}]`))
		case "/sentences/a.json":
			_, _ = w.Write([]byte(`[{"id":9,"uuid":"new7","hitokoto":"同步后的新句子","type":"a","from":"远端","length":7}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer bundle.Close()

	_, router := newTestServer(t)
	admin := setupAdmin(t, router)
	if update := updateSettings(t, router, admin.Token, map[string]any{"quotes.sentences_url": bundle.URL}); update.Code != http.StatusOK {
		t.Fatalf("set sentences url = %d %s", update.Code, update.Body.String())
	}
	syncResponse := call(router, http.MethodPost, "/api/v1/admin/quotes/sync", nil, admin.Token)
	if syncResponse.Code != http.StatusOK ||
		!bytes.Contains(syncResponse.Body.Bytes(), []byte(`"changed":true`)) ||
		!bytes.Contains(syncResponse.Body.Bytes(), []byte(`"bundle_version":"test-2"`)) {
		t.Fatalf("sync quotes = %d %s", syncResponse.Code, syncResponse.Body.String())
	}
	sentence := call(router, http.MethodGet, "/api/v1/sentences/new7", nil, "")
	if sentence.Code != http.StatusOK || !bytes.Contains(sentence.Body.Bytes(), []byte(`同步后的新句子`)) {
		t.Fatalf("sentence after sync = %d %s", sentence.Code, sentence.Body.String())
	}
	secondSync := call(router, http.MethodPost, "/api/v1/admin/quotes/sync", nil, admin.Token)
	if secondSync.Code != http.StatusOK || !bytes.Contains(secondSync.Body.Bytes(), []byte(`"changed":false`)) {
		t.Fatalf("second sync quotes = %d %s", secondSync.Code, secondSync.Body.String())
	}
	// Regular users cannot trigger a sync.
	user := registerUser(t, router, "reader_1", "reader@example.com")
	if forbidden := call(router, http.MethodPost, "/api/v1/admin/quotes/sync", nil, user.Token); forbidden.Code != http.StatusForbidden {
		t.Fatalf("non-admin sync = %d %s", forbidden.Code, forbidden.Body.String())
	}
}

func TestPersonalAPIKeyPrioritizesFavorites(t *testing.T) {
	router := testRouter(t)
	setupAdmin(t, router)
	user := registerUser(t, router, "reader_1", "reader@example.com")

	if info := call(router, http.MethodGet, "/api/v1/auth/api-key", nil, user.Token); info.Code != http.StatusOK || !bytes.Contains(info.Body.Bytes(), []byte(`"has_key":false`)) {
		t.Fatalf("initial api key info = %d %s", info.Code, info.Body.String())
	}
	generated := call(router, http.MethodPost, "/api/v1/auth/api-key", nil, user.Token)
	if generated.Code != http.StatusCreated {
		t.Fatalf("generate api key = %d %s", generated.Code, generated.Body.String())
	}
	var keyPayload struct {
		Data struct {
			HasKey bool   `json:"has_key"`
			APIKey string `json:"api_key"`
			Prefix string `json:"prefix"`
		} `json:"data"`
	}
	if err := json.Unmarshal(generated.Body.Bytes(), &keyPayload); err != nil {
		t.Fatal(err)
	}
	apiKey := keyPayload.Data.APIKey
	if !strings.HasPrefix(apiKey, "hkg_") || keyPayload.Data.Prefix == "" || !keyPayload.Data.HasKey {
		t.Fatalf("api key payload = %+v", keyPayload)
	}
	if masked := call(router, http.MethodGet, "/api/v1/auth/api-key", nil, user.Token); masked.Code != http.StatusOK || bytes.Contains(masked.Body.Bytes(), []byte(apiKey)) {
		t.Fatalf("api key info should be masked = %s", masked.Body.String())
	}
	if favorite := call(router, http.MethodPost, "/api/v1/favorites", map[string]string{"uuid": "a4"}, user.Token); favorite.Code != http.StatusCreated {
		t.Fatalf("favorite = %d %s", favorite.Code, favorite.Body.String())
	}
	// Both a4 (favorite, 4 chars) and a8 (8 chars) match the 4..8 length range;
	// providing the key repeatedly must always prioritize the favorite a4.
	for range 20 {
		withKey := call(router, http.MethodGet, "/v2?key="+url.QueryEscape(apiKey)+"&c=a&min_length=4&max_length=8", nil, "")
		if withKey.Code != http.StatusOK || !bytes.Contains(withKey.Body.Bytes(), []byte(`"uuid":"a4"`)) {
			t.Fatalf("quote with key = %d %s", withKey.Code, withKey.Body.String())
		}
	}
	// When no favorite matches the filters, fall back to the normal random pool.
	fallback := call(router, http.MethodGet, "/api/v1/quote?key="+url.QueryEscape(apiKey)+"&c=a&min_length=8&max_length=8", nil, "")
	if fallback.Code != http.StatusOK || !bytes.Contains(fallback.Body.Bytes(), []byte(`"uuid":"a8"`)) {
		t.Fatalf("quote fallback without matching favorite = %d %s", fallback.Code, fallback.Body.String())
	}
	headerReq := httptest.NewRequest(http.MethodGet, "/api/v1/quote?c=a&min_length=4&max_length=8", nil)
	headerReq.Header.Set("X-API-Key", apiKey)
	headerRec := httptest.NewRecorder()
	router.ServeHTTP(headerRec, headerReq)
	if headerRec.Code != http.StatusOK || !bytes.Contains(headerRec.Body.Bytes(), []byte(`"uuid":"a4"`)) {
		t.Fatalf("quote with header key = %d %s", headerRec.Code, headerRec.Body.String())
	}
	if invalid := call(router, http.MethodGet, "/v2?key=not-a-valid-key", nil, ""); invalid.Code != http.StatusUnauthorized {
		t.Fatalf("invalid api key = %d %s", invalid.Code, invalid.Body.String())
	}
	if public := call(router, http.MethodGet, "/v2", nil, ""); public.Code != http.StatusOK {
		t.Fatalf("public quote without key = %d", public.Code)
	}
	if deleted := call(router, http.MethodDelete, "/api/v1/auth/api-key", nil, user.Token); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete api key = %d", deleted.Code)
	}
	if revoked := call(router, http.MethodGet, "/v2?key="+url.QueryEscape(apiKey), nil, ""); revoked.Code != http.StatusUnauthorized {
		t.Fatalf("revoked api key = %d", revoked.Code)
	}
}

func TestOAuthLoginWithOauthGoStub(t *testing.T) {
	oauthStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/oauth/providers":
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":[{"name":"gitee","display_name":"Gitee","category":"social"}]}`))
		case "/connect.php":
			query := r.URL.Query()
			if query.Get("appid") != "app-1" || query.Get("appkey") != "key-1" {
				_, _ = w.Write([]byte(`{"code":1,"msg":"appkey 校验失败"}`))
				return
			}
			switch query.Get("act") {
			case "login":
				if query.Get("type") != "gitee" || !strings.HasSuffix(query.Get("redirect_uri"), "/api/v1/auth/oauth/callback") {
					_, _ = w.Write([]byte(`{"code":1,"msg":"参数错误"}`))
					return
				}
				_, _ = w.Write([]byte(`{"code":0,"msg":"succ","type":"gitee","url":"https://passport.example/authorize?state=abc"}`))
			case "callback":
				if query.Get("code") == "good-code" {
					_, _ = w.Write([]byte(`{"code":0,"msg":"succ","type":"gitee","access_token":"tok","social_uid":"uid-100","faceimg":"https://avatar.example/1.png","nickname":"张三","location":"广东","gender":"男","ip":"1.2.3.4"}`))
					return
				}
				_, _ = w.Write([]byte(`{"code":2,"msg":"未完成登录","type":"gitee"}`))
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer oauthStub.Close()

	router := testRouter(t)
	admin := setupAdmin(t, router)
	update := updateSettings(t, router, admin.Token, map[string]any{
		"oauth.enabled":   true,
		"oauth.base_url":  oauthStub.URL,
		"oauth.appid":     "app-1",
		"oauth.appkey":    "key-1",
		"oauth.providers": "",
	})
	if update.Code != http.StatusOK {
		t.Fatalf("oauth settings = %d %s", update.Code, update.Body.String())
	}

	providers := call(router, http.MethodGet, "/api/v1/auth/oauth/providers", nil, "")
	if providers.Code != http.StatusOK || !bytes.Contains(providers.Body.Bytes(), []byte(`"enabled":true`)) || !bytes.Contains(providers.Body.Bytes(), []byte(`"name":"gitee"`)) {
		t.Fatalf("oauth providers = %d %s", providers.Code, providers.Body.String())
	}

	loginOnce := func(code string) (auth.Session, *httptest.ResponseRecorder) {
		startReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/start/gitee?next=%2Ffavorites", nil)
		startRec := httptest.NewRecorder()
		router.ServeHTTP(startRec, startReq)
		if startRec.Code != http.StatusFound || startRec.Header().Get("Location") != "https://passport.example/authorize?state=abc" {
			t.Fatalf("oauth start = %d location=%q body=%s", startRec.Code, startRec.Header().Get("Location"), startRec.Body.String())
		}
		cookies := startRec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatal("oauth start should set state cookie")
		}
		callbackReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/callback?type=gitee&code="+code, nil)
		for _, cookie := range cookies {
			callbackReq.AddCookie(cookie)
		}
		callbackRec := httptest.NewRecorder()
		router.ServeHTTP(callbackRec, callbackReq)
		if callbackRec.Code != http.StatusFound {
			t.Fatalf("oauth callback = %d %s", callbackRec.Code, callbackRec.Body.String())
		}
		location := callbackRec.Header().Get("Location")
		if !strings.HasPrefix(location, "/oauth/callback#") {
			t.Fatalf("oauth callback location = %q", location)
		}
		fragment, err := url.ParseQuery(strings.TrimPrefix(location, "/oauth/callback#"))
		if err != nil {
			t.Fatal(err)
		}
		if fragment.Get("next") != "/favorites" {
			t.Fatalf("oauth next = %q", fragment.Get("next"))
		}
		token := fragment.Get("token")
		if token == "" {
			t.Fatal("oauth callback missing token")
		}
		me := call(router, http.MethodGet, "/api/v1/auth/me", nil, token)
		if me.Code != http.StatusOK {
			t.Fatalf("oauth me = %d %s", me.Code, me.Body.String())
		}
		var payload struct {
			User auth.User `json:"user"`
		}
		if err := json.Unmarshal(me.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload.User.Role != "user" || payload.User.Username == "" {
			t.Fatalf("oauth user = %+v", payload.User)
		}
		return auth.Session{Token: token, User: payload.User}, callbackRec
	}

	first, _ := loginOnce("good-code")
	second, _ := loginOnce("good-code")
	if first.User.ID != second.User.ID {
		t.Fatalf("oauth should bind to the same local user: %d vs %d", first.User.ID, second.User.ID)
	}

	// Callback without a state cookie must fail back to the login page.
	noCookieReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/callback?type=gitee&code=good-code", nil)
	noCookieRec := httptest.NewRecorder()
	router.ServeHTTP(noCookieRec, noCookieReq)
	if noCookieRec.Code != http.StatusFound || !strings.HasPrefix(noCookieRec.Header().Get("Location"), "/login?oauth_error=") {
		t.Fatalf("missing state callback = %d %q", noCookieRec.Code, noCookieRec.Header().Get("Location"))
	}

	// OauthGo code=2 error should redirect to login with an error message.
	startReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/start/gitee", nil)
	startRec := httptest.NewRecorder()
	router.ServeHTTP(startRec, startReq)
	badCallbackReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/callback?type=gitee&code=used-code", nil)
	for _, cookie := range startRec.Result().Cookies() {
		badCallbackReq.AddCookie(cookie)
	}
	badCallbackRec := httptest.NewRecorder()
	router.ServeHTTP(badCallbackRec, badCallbackReq)
	if badCallbackRec.Code != http.StatusFound || !strings.HasPrefix(badCallbackRec.Header().Get("Location"), "/login?oauth_error=") {
		t.Fatalf("failed oauth callback = %d %q", badCallbackRec.Code, badCallbackRec.Header().Get("Location"))
	}
}

func TestOAuthConfiguredProvidersAndIncompleteCallbackBeforeSetup(t *testing.T) {
	router := testRouter(t)
	admin := setupAdmin(t, router)
	if update := updateSettings(t, router, admin.Token, map[string]any{
		"oauth.enabled": true, "oauth.base_url": "https://oauth.example",
		"oauth.appid": "a", "oauth.appkey": "b", "oauth.providers": "qq, gitee\nwechat",
	}); update.Code != http.StatusOK {
		t.Fatalf("configured providers = %d %s", update.Code, update.Body.String())
	}
	providers := call(router, http.MethodGet, "/api/v1/auth/oauth/providers", nil, "")
	if !bytes.Contains(providers.Body.Bytes(), []byte(`"name":"qq"`)) || !bytes.Contains(providers.Body.Bytes(), []byte(`"name":"wechat"`)) || !bytes.Contains(providers.Body.Bytes(), []byte(`"display_name":"微信"`)) {
		t.Fatalf("configured providers response = %s", providers.Body.String())
	}
}
