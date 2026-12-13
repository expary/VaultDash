package utils

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	dbIdentifierRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pathSegmentRe    = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	unsafeFileNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
)

func IsSafeDBIdentifier(identifier string) bool {
	return dbIdentifierRe.MatchString(identifier)
}

func QuoteMysqlIdentifier(identifier string) (string, error) {
	if !IsSafeDBIdentifier(identifier) {
		return "", fmt.Errorf("非法数据库标识符: %s", identifier)
	}
	return "`" + identifier + "`", nil
}

func QuotePostgresIdentifier(identifier string) (string, error) {
	if !IsSafeDBIdentifier(identifier) {
		return "", fmt.Errorf("非法数据库标识符: %s", identifier)
	}
	return `"` + identifier + `"`, nil
}

func QuoteMssqlIdentifier(identifier string) (string, error) {
	if !IsSafeDBIdentifier(identifier) {
		return "", fmt.Errorf("非法数据库标识符: %s", identifier)
	}
	return "[" + identifier + "]", nil
}

func QuoteSqliteIdentifier(identifier string) (string, error) {
	if !IsSafeDBIdentifier(identifier) {
		return "", fmt.Errorf("非法数据库标识符: %s", identifier)
	}
	return `"` + identifier + `"`, nil
}

func SafeFileName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	ext := strings.ToLower(filepath.Ext(base))
	stem := strings.TrimSuffix(base, ext)
	stem = unsafeFileNameRe.ReplaceAllString(stem, "_")
	stem = strings.Trim(stem, "._-")
	if stem == "" {
		stem = "file"
	}
	if len(stem) > 80 {
		stem = stem[:80]
	}
	if ext != "" {
		if len(ext) > 16 || unsafeFileNameRe.MatchString(strings.TrimPrefix(ext, ".")) {
			ext = ""
		}
	}
	return stem + ext
}

func SafeUploadFileName(name string) string {
	safeName := SafeFileName(name)
	ext := filepath.Ext(safeName)
	stem := strings.TrimSuffix(safeName, ext)
	return fmt.Sprintf("%s_%s%s", MD5V([]byte(stem)), time.Now().Format("20060102150405"), ext)
}

func SafeObjectKey(name string) string {
	safeName := SafeFileName(name)
	return fmt.Sprintf("%d_%s", time.Now().UnixNano(), safeName)
}

func SafePathSegment(segment string) (string, error) {
	segment = strings.TrimSpace(segment)
	if segment == "" || segment == "." || segment == ".." {
		return "", errors.New("路径片段不能为空")
	}
	if len(segment) > 128 || !pathSegmentRe.MatchString(segment) || strings.ContainsAny(segment, `/\`) {
		return "", errors.New("路径片段不合法")
	}
	return segment, nil
}
