package quote

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStoreSelectRandomHonorsCategoryAndLength(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, "version.json"), `{"bundle_version":"1","updated_at":1,"categories":{"path":"categories.json"},"sentences":[{"path":"sentences/a.json"},{"path":"sentences/c.json"}]}`)
	writeFixture(t, filepath.Join(root, "categories.json"), `[{"id":1,"name":"动画","key":"a"},{"id":2,"name":"游戏","key":"c"}]`)
	writeFixture(t, filepath.Join(root, "sentences", "a.json"), `[{"id":1,"uuid":"a4","hitokoto":"四字短句","type":"a","length":4},{"id":2,"uuid":"a8","hitokoto":"这是八个字的句子","type":"a","length":8}]`)
	writeFixture(t, filepath.Join(root, "sentences", "c.json"), `[{"id":3,"uuid":"c5","hitokoto":"五字游戏句","type":"c","length":5}]`)

	store := NewStore(root)
	if err := store.Reload(); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		sentence, ok := store.SelectRandom([]string{"a"}, 0, 6)
		if !ok || sentence.UUID != "a4" {
			t.Fatalf("分类 a 长度 0..6 = %q, %v", sentence.UUID, ok)
		}
		if _, ok := store.SelectRandom([]string{"missing"}, 0, 100); ok {
			t.Fatal("未知分类不应返回结果")
		}
		all, ok := store.SelectRandom([]string{"all", "a"}, 0, 100)
		if !ok || all.Type == "" {
			t.Fatal("all 与具体分类并集应可正常选择")
		}
	}
	if sentence, ok := store.SelectRandom([]string{"c"}, 5, 5); !ok || sentence.UUID != "c5" {
		t.Fatalf("闭区间筛选错误: %q, %v", sentence.UUID, ok)
	}
}

func TestStoreSelectFromFavoritesHonorsFilters(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, "version.json"), `{"bundle_version":"1","updated_at":1,"categories":{"path":"categories.json"},"sentences":[{"path":"sentences/a.json"},{"path":"sentences/c.json"}]}`)
	writeFixture(t, filepath.Join(root, "categories.json"), `[{"id":1,"name":"动画","key":"a"},{"id":2,"name":"游戏","key":"c"}]`)
	writeFixture(t, filepath.Join(root, "sentences", "a.json"), `[{"id":1,"uuid":"a4","hitokoto":"四字短句","type":"a","length":4},{"id":2,"uuid":"a8","hitokoto":"这是八个字的句子","type":"a","length":8}]`)
	writeFixture(t, filepath.Join(root, "sentences", "c.json"), `[{"id":3,"uuid":"c5","hitokoto":"五字游戏句","type":"c","length":5}]`)

	store := NewStore(root)
	if err := store.Reload(); err != nil {
		t.Fatal(err)
	}
	// Only favorited UUIDs are considered, matching category and length.
	for range 20 {
		sentence, ok := store.SelectFrom([]string{"a4", "c5", "missing"}, nil, 0, 30)
		if !ok || (sentence.UUID != "a4" && sentence.UUID != "c5") {
			t.Fatalf("favorites selection = %q, %v", sentence.UUID, ok)
		}
		if sentence, ok := store.SelectFrom([]string{"a4", "c5"}, []string{"c"}, 5, 5); !ok || sentence.UUID != "c5" {
			t.Fatalf("category/length filtered favorite = %q, %v", sentence.UUID, ok)
		}
		if _, ok := store.SelectFrom([]string{"a4", "c5"}, []string{"a"}, 5, 6); ok {
			t.Fatal("no favorite should match a/5..6")
		}
		if _, ok := store.SelectFrom(nil, nil, 0, 100); ok {
			t.Fatal("empty favorites should not match")
		}
	}
}

func TestUpdaterRejectsTraversalWithoutReplacingBundle(t *testing.T) {
	var mu sync.Mutex
	version := `{"bundle_version":"1","updated_at":1,"categories":{"path":"categories.json"},"sentences":[{"path":"sentences/a.json"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/version.json":
			_, _ = w.Write([]byte(version))
		case "/categories.json":
			_, _ = w.Write([]byte(`[{"id":1,"name":"动画","key":"a"}]`))
		case "/sentences/a.json":
			_, _ = w.Write([]byte(`[{"id":1,"uuid":"u1","hitokoto":"短句","type":"a","length":2}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	updater := NewUpdater(root, server.URL)
	changed, err := updater.Sync()
	if err != nil || !changed {
		t.Fatalf("首次同步 = %v, %v", changed, err)
	}
	changed, err = updater.Sync()
	if err != nil || changed {
		t.Fatalf("同版本同步 = %v, %v", changed, err)
	}

	mu.Lock()
	version = `{"bundle_version":"2","updated_at":2,"categories":{"path":"../outside.json"},"sentences":[{"path":"sentences/a.json"}]}`
	mu.Unlock()
	if changed, err := updater.Sync(); err == nil || changed {
		t.Fatalf("越界路径应同步失败，得到 %v, %v", changed, err)
	}
	local, err := readVersion(filepath.Join(root, "version.json"))
	if err != nil {
		t.Fatal(err)
	}
	if local.BundleVersion != "1" {
		t.Fatalf("失败更新改写了版本: %s", local.BundleVersion)
	}
	if _, err := os.Stat(filepath.Join(root, "..", "outside.json")); !os.IsNotExist(err) {
		t.Fatalf("越界文件被写入: %v", err)
	}
}
