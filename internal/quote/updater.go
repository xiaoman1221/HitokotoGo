package quote

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	maxVersionBytes = 1 << 20
	maxBundleBytes  = 64 << 20
)

type Updater struct {
	mu      sync.Mutex
	dataDir string
	baseURL string
	client  *http.Client
}

func NewUpdater(dataDir, baseURL string) *Updater {
	return &Updater{
		dataDir: dataDir,
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

// SetBaseURL updates the remote bundle root used by subsequent syncs.
func (u *Updater) SetBaseURL(baseURL string) {
	u.mu.Lock()
	u.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	u.mu.Unlock()
}

// Sync 比较远端版本并下载完整句子包，返回本地数据是否发生变化。
func (u *Updater) Sync() (bool, error) {
	return u.sync(false)
}

// Repair 不比较版本，强制重新下载当前远端句子包。
func (u *Updater) Repair() error {
	_, err := u.sync(true)
	return err
}

func (u *Updater) sync(force bool) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.baseURL == "" {
		return false, fmt.Errorf("SENTENCES_URL 未配置")
	}
	remote, err := u.readRemoteVersion()
	if err != nil {
		return false, fmt.Errorf("读取远端版本失败: %w", err)
	}
	local, err := readVersion(filepath.Join(u.dataDir, "version.json"))
	if !force && err == nil && local.BundleVersion == remote.BundleVersion && local.UpdatedAt == remote.UpdatedAt {
		return false, nil
	}
	if err := u.downloadAll(remote); err != nil {
		return false, err
	}
	return true, nil
}

func (u *Updater) readRemoteVersion() (*Version, error) {
	resp, err := u.client.Get(u.baseURL + "/version.json")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	body, err := readLimited(resp.Body, maxVersionBytes)
	if err != nil {
		return nil, err
	}
	var version Version
	if err := json.Unmarshal(body, &version); err != nil {
		return nil, err
	}
	if err := ValidateVersion(&version); err != nil {
		return nil, err
	}
	return &version, nil
}

type downloadTarget struct {
	relPath  string
	validate func([]byte) error
}

func (u *Updater) downloadAll(version *Version) error {
	if err := os.MkdirAll(filepath.Join(u.dataDir, "sentences"), 0o755); err != nil {
		return err
	}
	targets := make([]downloadTarget, 0, len(version.Sentences)+2)
	targets = append(targets, downloadTarget{relPath: version.Categories.Path, validate: validateCategoriesData})
	for _, bundle := range version.Sentences {
		targets = append(targets, downloadTarget{relPath: bundle.Path, validate: validateSentencesData})
	}
	targets = append(targets, downloadTarget{relPath: "version.json", validate: validateVersionData})

	staging, err := os.MkdirTemp(u.dataDir, ".bundle-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()

	type stagedTarget struct {
		relPath   string
		stagePath string
		finalPath string
	}
	staged := make([]stagedTarget, 0, len(targets))
	seen := make(map[string]struct{}, len(targets))
	for i, target := range targets {
		rel, err := safeRelativePath(target.relPath)
		if err != nil {
			return fmt.Errorf("句子包路径非法: %w", err)
		}
		if _, duplicate := seen[rel]; duplicate {
			return fmt.Errorf("句子包声明了重复路径 %q", rel)
		}
		seen[rel] = struct{}{}
		stagePath := filepath.Join(staging, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(stagePath), 0o755); err != nil {
			return err
		}
		url := u.baseURL + "/" + rel
		if i == len(targets)-1 {
			url = u.baseURL + "/version.json"
		}
		if err := u.downloadJSON(url, stagePath, target.validate); err != nil {
			return fmt.Errorf("下载 %s 失败: %w", rel, err)
		}
		staged = append(staged, stagedTarget{
			relPath: rel, stagePath: stagePath, finalPath: filepath.Join(u.dataDir, filepath.FromSlash(rel)),
		})
	}

	// 所有文件下载并校验后才开始替换；version.json 固定排在最后。
	for _, target := range staged {
		if err := os.MkdirAll(filepath.Dir(target.finalPath), 0o755); err != nil {
			return err
		}
		if err := os.Rename(target.stagePath, target.finalPath); err != nil {
			return fmt.Errorf("提交 %s 失败: %w", target.relPath, err)
		}
	}
	return nil
}

func (u *Updater) downloadJSON(url, target string, validate func([]byte) error) error {
	resp, err := u.client.Get(url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	tmp := target + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	data, copyErr := readLimited(resp.Body, maxBundleBytes)
	if copyErr == nil {
		_, copyErr = out.Write(data)
	}
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if err := validate(data); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("内容校验失败: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func readVersion(path string) (*Version, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var version Version
	if err := json.Unmarshal(data, &version); err != nil {
		return nil, err
	}
	if err := ValidateVersion(&version); err != nil {
		return nil, err
	}
	return &version, nil
}

func validateVersionData(data []byte) error {
	var version Version
	if err := json.Unmarshal(data, &version); err != nil {
		return err
	}
	return ValidateVersion(&version)
}

func validateCategoriesData(data []byte) error {
	var categories []Category
	if err := json.Unmarshal(data, &categories); err != nil {
		return err
	}
	return validateCategories(categories)
}

func validateSentencesData(data []byte) error {
	var sentences []Sentence
	if err := json.Unmarshal(data, &sentences); err != nil {
		return err
	}
	if sentences == nil {
		return fmt.Errorf("句子文件顶层必须是 JSON 数组")
	}
	return nil
}

func readLimited(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("远程文件超过 %d 字节限制", limit)
	}
	return data, nil
}

func safeRelativePath(input string) (string, error) {
	if input == "" || strings.Contains(input, "\\") || strings.Contains(input, ":") || strings.ContainsRune(input, '\x00') {
		return "", fmt.Errorf("包含不允许的字符: %q", input)
	}
	cleaned := path.Clean(strings.TrimLeft(input, "/"))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("路径越出数据目录: %q", input)
	}
	return cleaned, nil
}
