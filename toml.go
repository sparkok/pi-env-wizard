package main

// 极简 TOML 子集解析/渲染，只覆盖本项目用到的形态：
//   key = value          顶层键值对（不支持 [节]）
//   value: "字符串" / true|false / 整数 / ["s1","s2"] 单行字符串数组 / 裸词（见 bare）
// 键统一转小写存取（本项目字段名大小写不敏感处理，如 baseUrl → baseurl）。

import (
	"fmt"
	"strconv"
	"strings"
)

// bare 是不带引号的裸词值（严格 TOML 不允许这种值，属本向导的扩展约定）：
// model_*.toml 里 apiKey 不带引号即表示环境变量名，如 apiKey = OPEN_BMB_API_KEY；
// 其余字段仍应按标准 TOML 写法（字符串加引号）。
type bare string

// parseTOML 把数据解析成 map；解析不了的行直接跳过（容错优先）
func parseTOML(data []byte) map[string]any {
	m := map[string]any{}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.Index(line, "=")
		if i < 0 {
			continue
		}
		key := strings.ToLower(strings.Trim(strings.TrimSpace(line[:i]), `"'`))
		val := strings.TrimSpace(line[i+1:])
		if idx := indexUnquoted(val, '#'); idx >= 0 {
			val = strings.TrimSpace(val[:idx])
		}
		if key == "" || val == "" {
			continue
		}
		m[key] = parseValue(val)
	}
	return m
}

// indexUnquoted 找引号外的字符位置（用于剔除 # 行尾注释）
func indexUnquoted(s string, c byte) int {
	var inQuote, esc bool
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if esc {
			esc = false
			continue
		}
		switch {
		case ch == '\\':
			esc = true
		case ch == '"':
			inQuote = !inQuote
		case ch == c && !inQuote:
			return i
		}
	}
	return -1
}

func parseValue(v string) any {
	if strings.HasPrefix(v, "[") {
		var arr []string
		inner := strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
		for _, part := range strings.Split(inner, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if s, err := strconv.Unquote(part); err == nil {
				arr = append(arr, s)
			} else {
				arr = append(arr, strings.Trim(part, `"'`))
			}
		}
		return arr
	}
	switch v {
	case "true":
		return true
	case "false":
		return false
	}
	if n, err := strconv.Atoi(v); err == nil {
		return n
	}
	if s, err := strconv.Unquote(v); err == nil {
		return s
	}
	// 带引号开头（含单引号 literal string / 畸形未闭合）：剥引号按字符串处理
	if v[0] == '"' || v[0] == '\'' {
		return strings.Trim(v, `"'`)
	}
	// 不带引号的裸词（apiKey 约定 = 环境变量名）
	return bare(v)
}

// --- 取值辅助（keys 依次尝试，都不在则返回零值） ---

func tStr(m map[string]any, keys ...string) string {
	v, _ := tStrKind(m, keys...)
	return v
}

// tStrKind 取字符串值并区分来源: isBare=false 为引号字符串，isBare=true 为
// 不带引号的裸词（model_*.toml 的 apiKey 约定: 裸词 = 环境变量名）
func tStrKind(m map[string]any, keys ...string) (v string, isBare bool) {
	for _, k := range keys {
		switch t := m[k].(type) {
		case string:
			return t, false
		case bare:
			return string(t), true
		}
	}
	return "", false
}

func tBool(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if v, ok := m[k].(bool); ok {
			return v
		}
	}
	return false
}

func tInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k].(int); ok {
			return v
		}
	}
	return 0
}

func tArr(m map[string]any, keys ...string) []string {
	for _, k := range keys {
		if v, ok := m[k].([]string); ok {
			return v
		}
	}
	return nil
}

// --- 渲染 ---

// tomq 以 TOML basic string 形式安全输出字符串
func tomq(s string) string { return strconv.Quote(s) }

func joinQuoted(ss []string) string {
	parts := make([]string, len(ss))
	for i, s := range ss {
		parts[i] = tomq(s)
	}
	return strings.Join(parts, ", ")
}

func renderTOMLKV(key string, v any) string {
	switch t := v.(type) {
	case string:
		return fmt.Sprintf("%s = %s", key, tomq(t))
	case bool:
		return fmt.Sprintf("%s = %t", key, t)
	case int:
		return fmt.Sprintf("%s = %d", key, t)
	case []string:
		return fmt.Sprintf("%s = [%s]", key, joinQuoted(t))
	default:
		return ""
	}
}
