package ingestion

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var bearerSecret = regexp.MustCompile(`(?i)\bBearer\s+[^\s"'<>]+`)
var assignedSecret = regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|refresh[_-]?token|password|client[_-]?secret|authorization|cookie)["']?\s*[=:]\s*["']?)[^\s,"';&<>]+`)
var secretKey = regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{12,}\b`)
var urlSecret = regexp.MustCompile(`(?i)([?&](?:token|api_key|key|password|secret|access_token)=)[^&#\s"']+`)

func RedactText(value string) string {
	value = bearerSecret.ReplaceAllString(value, "Bearer [REDACTED]")
	value = assignedSecret.ReplaceAllString(value, "${1}[REDACTED]")
	value = secretKey.ReplaceAllString(value, "[REDACTED]")
	return urlSecret.ReplaceAllString(value, "${1}[REDACTED]")
}

func sensitiveKey(key string) bool {
	key = strings.ToLower(strings.NewReplacer("-", "", "_", "", ".", "").Replace(key))
	switch key {
	case "xapikey", "xgoogapikey", "xauthtoken", "deepseekkey", "openaikey", "anthropickey", "awsaccesskeyid", "awssecretaccesskey", "secretaccesskey", "accesskeyid", "sessiontoken", "authorization", "proxyauthorization", "cookie", "setcookie", "password", "passwd", "apikey", "token", "accesstoken", "refreshtoken", "clientsecret", "secret", "signingkey":
		return true
	}
	return false
}

func Redact(value any) any {
	// JSON normalization copies caller-owned maps and handles structs consistently.
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("[unserializable %T]", value)
	}
	var normalized any
	if json.Unmarshal(encoded, &normalized) != nil {
		return nil
	}
	var walk func(any) any
	walk = func(v any) any {
		switch item := v.(type) {
		case string:
			return RedactText(item)
		case map[string]any:
			for key, child := range item {
				if sensitiveKey(key) {
					item[key] = "[REDACTED]"
				} else {
					item[key] = walk(child)
				}
			}
		case []any:
			for index, child := range item {
				item[index] = walk(child)
			}
		}
		return v
	}
	return walk(normalized)
}
