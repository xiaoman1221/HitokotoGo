package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"HitokotoGo/internal/auth"
	"HitokotoGo/internal/config"
	"HitokotoGo/internal/database"
	"HitokotoGo/internal/metrics"
	"HitokotoGo/internal/quote"
	"HitokotoGo/internal/repository"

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

func testRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	writeTestData(t, dataDir, "version.json", `{"bundle_version":"test-1","updated_at":1,"categories":{"path":"categories.json"},"sentences":[{"path":"sentences/a.json"}]}`)
	writeTestData(t, dataDir, "categories.json", `[{"id":1,"name":"动画","desc":"Anime","key":"a"}]`)
	writeTestData(t, dataDir, "sentences/a.json", `[{"id":1,"uuid":"a4","hitokoto":"四字短句","type":"a","from":"测试","length":4}]`)
	writeTestData(t, root, "frontend/index.html", `<div id="root">react shell</div>`)
	writeTestData(t, root, "frontend/openapi.yaml", "openapi: 3.1.0")
	writeTestData(t, root, "frontend/assets/app.js", "console.log('ok')")
	quotes := quote.NewStore(dataDir)
	if err := quotes.Reload(); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Environment:   "test",
		RefreshMillis: 5000, BackgroundAPI: "https://bg.test", BackgroundRefresh: true,
		Database: config.Database{Driver: "sqlite", DSN: filepath.Join(root, "test.db")},
		JWT:      config.JWT{Secret: []byte("0123456789abcdef0123456789abcdef"), Issuer: "test", TTL: time.Hour},
	}
	db, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	users := repository.NewUsers(db)
	tokens := auth.NewTokens(cfg.JWT)
	server := New(cfg, quotes, users, auth.NewService(users, tokens), tokens, metrics.New(), os.DirFS(filepath.Join(root, "frontend")))
	return server.Router()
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
	if stats.Total != 1 || stats.BundleVersion != "test-1" || stats.TotalQueries != 5 || len(stats.RequestSeries) != 15 {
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
	if legacyStats.Code != http.StatusOK || !bytes.Contains(legacyStats.Body.Bytes(), []byte(`"total":1`)) || !bytes.Contains(legacyStats.Body.Bytes(), []byte(`"load_1"`)) {
		t.Fatalf("legacy stats = %d %s", legacyStats.Code, legacyStats.Body.String())
	}
}

func TestRegisterJWTAndFavoritesFlow(t *testing.T) {
	router := testRouter(t)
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
	if session.Token == "" || session.User.Email != "reader@example.com" {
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
	if me := call(router, http.MethodGet, "/api/v1/auth/me", nil, session.Token); me.Code != http.StatusOK || !bytes.Contains(me.Body.Bytes(), []byte(`"username":"reader_1"`)) {
		t.Fatalf("me = %d %s", me.Code, me.Body.String())
	}
}
