package quote

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Store struct {
	mu             sync.RWMutex
	dataDir        string
	bundleVersion  string
	categories     []Category
	sentencesByKey map[string][]Sentence
	sentenceIndex  map[string]Sentence
	indexByKey     map[string]*categoryIndex
}

type categoryIndex struct {
	byLength []int
}

func NewStore(dataDir string) *Store { return &Store{dataDir: dataDir} }

func (s *Store) Reload() error {
	var version Version
	if err := readJSON(filepath.Join(s.dataDir, "version.json"), &version); err != nil {
		return fmt.Errorf("读取句子包版本失败: %w", err)
	}
	if err := ValidateVersion(&version); err != nil {
		return err
	}

	var categories []Category
	if err := readJSON(filepath.Join(s.dataDir, "categories.json"), &categories); err != nil {
		return fmt.Errorf("读取分类失败: %w", err)
	}
	if err := validateCategories(categories); err != nil {
		return err
	}

	byKey := make(map[string][]Sentence, len(categories)+1)
	all := make([]Sentence, 0)
	for _, category := range categories {
		var list []Sentence
		path := filepath.Join(s.dataDir, "sentences", category.Key+".json")
		if err := readJSON(path, &list); err != nil {
			return fmt.Errorf("读取分类 %s 失败: %w", category.Key, err)
		}
		if list == nil {
			return fmt.Errorf("分类 %s 的句子文件必须是 JSON 数组", category.Key)
		}
		byKey[category.Key] = list
		all = append(all, list...)
	}
	byKey["all"] = all

	index := make(map[string]Sentence, len(all))
	for _, sentence := range all {
		if sentence.UUID != "" {
			index[sentence.UUID] = sentence
		}
	}
	lengthIndex := make(map[string]*categoryIndex, len(byKey))
	for key, list := range byKey {
		order := make([]int, len(list))
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(i, j int) bool {
			return list[order[i]].Length < list[order[j]].Length
		})
		lengthIndex[key] = &categoryIndex{byLength: order}
	}

	s.mu.Lock()
	s.bundleVersion = version.BundleVersion
	s.categories = categories
	s.sentencesByKey = byKey
	s.sentenceIndex = index
	s.indexByKey = lengthIndex
	s.mu.Unlock()
	return nil
}

func (s *Store) Categories() []Category {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Category, len(s.categories))
	copy(out, s.categories)
	return out
}

func (s *Store) Stats() (int, string, []CategoryCount) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := make([]CategoryCount, 0, len(s.categories))
	for _, category := range s.categories {
		stats = append(stats, CategoryCount{
			Key: category.Key, Name: category.Name, Desc: category.Desc,
			Count: len(s.sentencesByKey[category.Key]),
		})
	}
	return len(s.sentencesByKey["all"]), s.bundleVersion, stats
}

func (s *Store) ByUUID(uuid string) (Sentence, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sentence, ok := s.sentenceIndex[uuid]
	return sentence, ok
}

func (s *Store) Has(uuid string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.sentenceIndex[uuid]
	return ok
}

func (s *Store) SelectRandom(categories []string, minLength, maxLength int) (Sentence, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keys := normalizeCategories(categories, s.indexByKey)
	if len(keys) == 0 {
		return Sentence{}, false
	}
	if len(keys) == 1 {
		return s.pickRange(keys[0], minLength, maxLength)
	}

	type rangeHit struct {
		key    string
		lo, hi int
	}
	hits := make([]rangeHit, 0, len(keys))
	total := 0
	for _, key := range keys {
		lo, hi := s.lengthRange(key, minLength, maxLength)
		if hi > lo {
			hits = append(hits, rangeHit{key: key, lo: lo, hi: hi})
			total += hi - lo
		}
	}
	if total == 0 {
		return Sentence{}, false
	}
	n := rand.IntN(total)
	for _, hit := range hits {
		size := hit.hi - hit.lo
		if n < size {
			return s.sentenceAt(hit.key, hit.lo+n), true
		}
		n -= size
	}
	return Sentence{}, false
}

// SelectFrom picks a random sentence from the given UUID list (for example a
// user's favorites) that matches the category and length constraints. It
// returns false when no candidate matches, letting the caller fall back to the
// global pool.
func (s *Store) SelectFrom(uuids []string, categories []string, minLength, maxLength int) (Sentence, bool) {
	if len(uuids) == 0 {
		return Sentence{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	anyCategory := len(categories) == 0
	requested := make(map[string]struct{}, len(categories))
	if !anyCategory {
		for _, key := range categories {
			if key == "" || key == "all" {
				anyCategory = true
				break
			}
			requested[key] = struct{}{}
		}
	}

	seen := make(map[string]struct{}, len(uuids))
	candidates := make([]Sentence, 0, len(uuids))
	for _, uuid := range uuids {
		if uuid == "" {
			continue
		}
		if _, duplicate := seen[uuid]; duplicate {
			continue
		}
		seen[uuid] = struct{}{}
		sentence, ok := s.sentenceIndex[uuid]
		if !ok {
			continue
		}
		if sentence.Length < minLength || sentence.Length > maxLength {
			continue
		}
		if !anyCategory {
			if _, ok := requested[sentence.Type]; !ok {
				continue
			}
		}
		candidates = append(candidates, sentence)
	}
	if len(candidates) == 0 {
		return Sentence{}, false
	}
	return candidates[rand.IntN(len(candidates))], true
}

func (s *Store) pickRange(key string, minLength, maxLength int) (Sentence, bool) {
	lo, hi := s.lengthRange(key, minLength, maxLength)
	if hi <= lo {
		return Sentence{}, false
	}
	return s.sentenceAt(key, lo+rand.IntN(hi-lo)), true
}

func (s *Store) sentenceAt(key string, position int) Sentence {
	index := s.indexByKey[key]
	return s.sentencesByKey[key][index.byLength[position]]
}

func (s *Store) lengthRange(key string, minLength, maxLength int) (int, int) {
	list := s.sentencesByKey[key]
	order := s.indexByKey[key].byLength
	lo := sort.Search(len(order), func(i int) bool { return list[order[i]].Length >= minLength })
	hi := sort.Search(len(order), func(i int) bool { return list[order[i]].Length > maxLength })
	return lo, hi
}

func normalizeCategories(input []string, available map[string]*categoryIndex) []string {
	if len(input) == 0 {
		return []string{"all"}
	}
	seen := make(map[string]struct{}, len(input))
	keys := make([]string, 0, len(input))
	for _, key := range input {
		if key == "" {
			key = "all"
		}
		if key == "all" {
			return []string{"all"}
		}
		if _, ok := available[key]; !ok {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	return keys
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func validCategoryKey(key string) bool {
	if key == "" || key == "all" {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func validateCategories(categories []Category) error {
	if len(categories) == 0 {
		return fmt.Errorf("分类文件不能为空")
	}
	seen := make(map[string]struct{}, len(categories))
	for _, category := range categories {
		if !validCategoryKey(category.Key) {
			return fmt.Errorf("分类 key %q 非法或与保留名称冲突", category.Key)
		}
		if _, duplicate := seen[category.Key]; duplicate {
			return fmt.Errorf("分类 key %q 重复", category.Key)
		}
		seen[category.Key] = struct{}{}
	}
	return nil
}

func ValidateVersion(version *Version) error {
	if strings.TrimSpace(version.BundleVersion) == "" {
		return fmt.Errorf("version.json 缺少 bundle_version")
	}
	if strings.TrimSpace(version.Categories.Path) == "" {
		return fmt.Errorf("version.json 缺少 categories.path")
	}
	if len(version.Sentences) == 0 {
		return fmt.Errorf("version.json 未声明任何句子包")
	}
	for i, bundle := range version.Sentences {
		if strings.TrimSpace(bundle.Path) == "" {
			return fmt.Errorf("version.json 的第 %d 个句子包缺少 path", i+1)
		}
	}
	return nil
}
