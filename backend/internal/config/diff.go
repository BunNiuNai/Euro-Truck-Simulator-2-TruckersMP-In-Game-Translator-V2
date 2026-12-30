package config

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// DiffConfig 比较「保存前」与「保存后」两份配置，返回人类可读的改动列表。
//
// 用途：设置页每次保存都把整份配置 PUT 回来，后端并不知道用户到底改了什么。
// 这里逐字段比较，把每一条 `字段: 旧值 → 新值` 写进日志，用户在「日志」标签页
// 里就能看到自己刚才动了哪些设置——相当于一个设置操作的审计记录。
//
// 规则：
//   - 按 json 字段名逐个比较顶层字段（reflect 遍历，新增字段自动纳入）
//   - LLMProviders 逐个、逐字段比较，报成 `llm_providers[索引].字段`
//   - AdMessages 按整体比较（一个字符串列表没有稳定的「第几条」语义）
//   - 密钥类字段永远脱敏：非空显示 `****`，空显示 `<空>`，绝不把明文写进日志
//   - 两份配置完全相同时返回空切片
func DiffConfig(before, after *Config) []string {
	if before == nil || after == nil {
		return nil
	}
	var out []string

	bv := reflect.ValueOf(*before)
	av := reflect.ValueOf(*after)
	bt := bv.Type()

	for i := 0; i < bt.NumField(); i++ {
		f := bt.Field(i)
		name := jsonName(f)
		if name == "" || name == "llm_providers" || name == "ad_messages" {
			continue
		}
		oldV, newV := bv.Field(i).Interface(), av.Field(i).Interface()
		if !reflect.DeepEqual(oldV, newV) {
			out = append(out, fmt.Sprintf("%s: %s → %s", name, formatValue(name, oldV), formatValue(name, newV)))
		}
	}

	out = append(out, diffAdMessages(before.AdMessages, after.AdMessages)...)
	out = append(out, diffProviders(before.LLMProviders, after.LLMProviders)...)
	return out
}

// diffProviders 逐个 Provider、逐字段比较。
//
// 用 id 配对而不是按下标：设置页允许删除中间某个 Provider，按下标比会把
// 之后所有条目都报成「改了」。没有 id（新建未保存）的条目退回按下标配对。
func diffProviders(oldList, newList []Provider) []string {
	var out []string
	oldByID := map[string]int{}
	usedOld := map[int]bool{}
	for i, p := range oldList {
		if p.ID != "" {
			oldByID[p.ID] = i
		}
	}

	for i, np := range newList {
		var op *Provider
		label := fmt.Sprintf("llm_providers[%d]", i)
		if np.ID != "" {
			if oi, ok := oldByID[np.ID]; ok && !usedOld[oi] {
				op = &oldList[oi]
				usedOld[oi] = true
			}
		} else if i < len(oldList) && oldList[i].ID == "" {
			op = &oldList[i]
			usedOld[i] = true
		}
		if np.Label != "" {
			label += "(" + np.Label + ")"
		}

		if op == nil {
			out = append(out, fmt.Sprintf("%s: <新增> %s / %s / %s", label,
				orEmpty(np.Label), orEmpty(np.Endpoint), orEmpty(np.Model)))
			continue
		}
		out = append(out, diffProviderFields(label, *op, np)...)
	}

	// 旧列表里没被配对到的就是被删除的
	for i, p := range oldList {
		if usedOld[i] {
			continue
		}
		out = append(out, fmt.Sprintf("llm_providers(%s): <删除>", orEmpty(p.Label)))
	}
	return out
}

func diffProviderFields(label string, o, n Provider) []string {
	var out []string
	ov := reflect.ValueOf(o)
	nv := reflect.ValueOf(n)
	t := ov.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name := jsonName(f)
		if name == "" || name == "id" {
			continue
		}
		oldV, newV := ov.Field(i).Interface(), nv.Field(i).Interface()
		if reflect.DeepEqual(oldV, newV) {
			continue
		}
		out = append(out, fmt.Sprintf("%s.%s: %s → %s", label, name,
			formatValue(name, oldV), formatValue(name, newV)))
	}
	return out
}

func diffAdMessages(oldList, newList []string) []string {
	if reflect.DeepEqual(oldList, newList) {
		return nil
	}
	return []string{fmt.Sprintf("ad_messages: %d 条 → %d 条", len(oldList), len(newList))}
}

// jsonName 取 json tag 的第一段；`json:"-"` 返回空。
func jsonName(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return ""
	}
	if i := strings.IndexByte(tag, ','); i >= 0 {
		tag = tag[:i]
	}
	return tag
}

// sensitiveKey 判断字段/键名是否属于密钥类，需要脱敏。
func sensitiveKey(name string) bool {
	n := strings.ToLower(name)
	for _, k := range []string{"key", "token", "secret", "password", "authorization", "auth"} {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}

// formatValue 把任意字段值渲染成适合写进日志的短文本，密钥脱敏。
func formatValue(name string, v any) string {
	if sensitiveKey(name) {
		return maskSecret(v)
	}
	switch x := v.(type) {
	case string:
		if x == "" {
			return "<空>"
		}
		if r := []rune(x); len(r) > 80 {
			return fmt.Sprintf("%q…", string(r[:80]))
		}
		return fmt.Sprintf("%q", x)
	case map[string]string:
		return formatStringMap(x)
	case map[string]any:
		return formatAnyMap(x)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		s := string(b)
		if r := []rune(s); len(r) > 120 {
			return string(r[:120]) + "…"
		}
		return s
	}
}

func formatStringMap(m map[string]string) string {
	if m == nil {
		return "<空>"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := m[k]
		if sensitiveKey(k) {
			v = maskSecret(v)
		} else {
			v = fmt.Sprintf("%q", v)
		}
		parts = append(parts, fmt.Sprintf("%s=%s", k, v))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func formatAnyMap(m map[string]any) string {
	if m == nil {
		return "<空>"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := m[k]
		if sensitiveKey(k) {
			if s, ok := v.(string); ok {
				v = maskSecret(s)
			} else {
				v = "****"
			}
		} else {
			b, err := json.Marshal(v)
			if err != nil {
				b = []byte(fmt.Sprintf("%v", v))
			}
			v = string(b)
		}
		parts = append(parts, fmt.Sprintf("%s=%v", k, v))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// maskSecret 只透露「有没有」与「长度」，不透露内容。
func maskSecret(v any) string {
	s, ok := v.(string)
	if !ok {
		return "****"
	}
	if s == "" {
		return "<空>"
	}
	return fmt.Sprintf("****(长度 %d)", len(s))
}

func orEmpty(s string) string {
	if s == "" {
		return "<空>"
	}
	return s
}
