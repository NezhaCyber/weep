// Package storage 负责运行期目录、结果缓存与原子落盘。
//
// 缓存里存的是明文口令样本，属于敏感数据：目录 0700、文件 0600，
// 且「写入先落临时文件再 rename」，避免中断留下半个 JSON。
package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"

	"github.com/NezhaCyber/weep/internal/constants"
)

// RuntimePaths 是一次运行会用到的一组绝对路径。
type RuntimePaths struct {
	Root  string
	Cache string
}

// HomeDir 返回当前用户的 HOME。测试里可用 WEEP_HOME 覆盖，
// 避免单测把文件写进开发者的真实家目录。
func HomeDir() string {
	if override := os.Getenv(constants.ENV_HOME); override != "" {
		return override
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}

	return home
}

// Runtime 计算并返回运行期目录（不创建）。
func Runtime() RuntimePaths {
	root := filepath.Join(HomeDir(), constants.CONFIG_DIR_NAME)

	return RuntimePaths{
		Root:  root,
		Cache: filepath.Join(root, constants.CACHE_DIR_NAME),
	}
}

// EnsureRuntimeDirs 创建缺失的目录，返回本次实际创建的路径。
// 返回新建清单而不是布尔值，是为了在首次运行时逐个提示「初始化了什么」。
func EnsureRuntimeDirs() ([]string, error) {
	runtime := Runtime()

	created := make([]string, 0, 2)

	for _, path := range []string{runtime.Root, runtime.Cache} {
		if _, err := os.Stat(path); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return created, err
		}

		if err := os.MkdirAll(path, constants.DIR_PERMISSION); err != nil {
			return created, err
		}

		created = append(created, path)
	}

	return created, nil
}

// CacheKey 是缓存条目的稳定标识：数据源 + 关键词 + 窗口。
//
// 把 start/limit 也算进 key，是因为 ProxyNova 的窗口语义：
// 「同一个词、不同起始位置」是不同结果集，混用会让 --start 悄悄失效。
func CacheKey(source string, keyword string, start int, limit int) string {
	payload := source + "\x00" + keyword + "\x00" +
		strconv.Itoa(start) + "\x00" + strconv.Itoa(limit)

	sum := sha256.Sum256([]byte(payload))

	return source + "-" + hex.EncodeToString(sum[:])[:16]
}

// CachePath 返回单条缓存文件路径。
func CachePath(key string) string {
	return filepath.Join(Runtime().Cache, sanitizeComponent(key)+".json")
}

// sanitizeComponent 把任意字符串压成安全文件名片段。
// 关键词里可能出现 / : @ 与空格，直接拼路径会越级或产生非法文件名。
func sanitizeComponent(value string) string {
	runes := []rune(value)

	for index, char := range runes {
		switch {
		case char >= 'a' && char <= 'z',
			char >= 'A' && char <= 'Z',
			char >= '0' && char <= '9',
			char == '.', char == '_', char == '-':
			continue
		default:
			runes[index] = '_'
		}
	}

	sanitized := string(runes)

	// "." 与 ".." 虽然不含分隔符，但拼上扩展名会得到隐藏文件或
	// 语义可疑的文件名；统一回落到占位名，避免困惑。
	switch sanitized {
	case "", ".", "..":
		return "cache"
	}

	return sanitized
}
