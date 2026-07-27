package data

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"passenger/internal/conf"

	"github.com/go-kratos/kratos/v2/log"
)

// RealNameVerifier verifies whether a real name and ID card number match.
type RealNameVerifier interface {
	Verify(ctx context.Context, realName string, idCardNo string) (bool, string, error)
}

type tencentRealNameVerifier struct {
	enabled  bool
	endpoint string
	appID    string
	appKey   string
	source   string
	client   *http.Client
	log      *log.Helper
}

// NewTencentRealNameVerifier creates the Tencent Cloud Market verifier.
func NewTencentRealNameVerifier(data *Data, logger log.Logger) RealNameVerifier {
	cfg := data.realNameVerifier
	timeout := 3 * time.Second
	if cfg.GetTimeout() != nil {
		timeout = cfg.GetTimeout().AsDuration()
	}
	return &tencentRealNameVerifier{
		enabled: cfg.GetEnabled(),
		endpoint: firstNonEmpty(
			os.Getenv("TENCENT_REAL_NAME_ENDPOINT"),
			cfg.GetEndpoint(),
		),
		appID: firstNonEmpty(
			os.Getenv("TENCENT_REAL_NAME_APP_ID"),
			cfg.GetAppId(),
		),
		appKey: firstNonEmpty(
			os.Getenv("TENCENT_REAL_NAME_APP_KEY"),
			cfg.GetAppKey(),
		),
		source: firstNonEmpty(cfg.GetSource(), "passenger"),
		client: &http.Client{Timeout: timeout},
		log:    log.NewHelper(logger),
	}
}

func (v *tencentRealNameVerifier) Verify(ctx context.Context, realName string, idCardNo string) (bool, string, error) {
	if !v.enabled {
		return true, "real name verifier disabled", nil
	}
	if strings.TrimSpace(v.endpoint) == "" {
		return false, "", fmt.Errorf("real name verifier endpoint is empty")
	}
	if strings.TrimSpace(v.appID) == "" || strings.TrimSpace(v.appKey) == "" {
		return false, "", fmt.Errorf("real name verifier app id or app key is empty")
	}

	payload := map[string]string{
		"name":   realName,
		"idcard": idCardNo,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return false, "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, bytes.NewReader(body))
	if err != nil {
		return false, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	v.sign(req)

	resp, err := v.client.Do(req)
	if err != nil {
		return false, "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return false, "", err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return false, "", fmt.Errorf("real name verifier status %d: %s", resp.StatusCode, string(respBody))
	}

	matched, message, known := parseVerifyResponse(respBody)
	if !known {
		return false, string(respBody), fmt.Errorf("unable to parse real name verifier response")
	}
	return matched, message, nil
}

func (v *tencentRealNameVerifier) sign(req *http.Request) {
	date := time.Now().UTC().Format(http.TimeFormat)
	req.Header.Set("Date", date)
	req.Header.Set("Source", v.source)

	signing := fmt.Sprintf("date: %s\nsource: %s", date, v.source)
	mac := hmac.New(sha1.New, []byte(v.appKey))
	mac.Write([]byte(signing))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	authorization := fmt.Sprintf(
		`hmac id="%s", algorithm="hmac-sha1", headers="date source", signature="%s"`,
		v.appID,
		signature,
	)
	req.Header.Set("Authorization", authorization)
}

func parseVerifyResponse(body []byte) (bool, string, bool) {
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return false, "", false
	}
	return parseVerifyNode(raw)
}

func parseVerifyNode(node interface{}) (bool, string, bool) {
	switch value := node.(type) {
	case map[string]interface{}:
		if matched, message, ok := parseVerifyFields(value); ok {
			return matched, message, true
		}
		for _, child := range value {
			if matched, message, ok := parseVerifyNode(child); ok {
				return matched, message, true
			}
		}
	case []interface{}:
		for _, child := range value {
			if matched, message, ok := parseVerifyNode(child); ok {
				return matched, message, true
			}
		}
	}
	return false, "", false
}

func parseVerifyFields(fields map[string]interface{}) (bool, string, bool) {
	message := readString(fields, "message", "msg", "reason", "desc")
	for _, key := range []string{"match", "matched", "valid", "is_valid", "success", "isok", "ok"} {
		if value, exists := fields[key]; exists {
			if matched, ok := parseBoolLike(value); ok {
				return matched, message, true
			}
		}
	}
	for _, key := range []string{"result", "resultCode", "result_code", "code", "status"} {
		if value, exists := fields[key]; exists {
			if matched, ok := parseResultLike(value); ok {
				return matched, message, true
			}
		}
	}
	return false, message, false
}

func parseBoolLike(value interface{}) (bool, bool) {
	switch v := value.(type) {
	case bool:
		return v, true
	case float64:
		return v == 1, true
	case string:
		normalized := strings.ToLower(strings.TrimSpace(v))
		switch normalized {
		case "true", "1", "yes", "ok", "success", "一致", "匹配", "认证一致":
			return true, true
		case "false", "0", "no", "fail", "failed", "不一致", "不匹配", "认证不一致":
			return false, true
		}
	}
	return false, false
}

func parseResultLike(value interface{}) (bool, bool) {
	switch v := value.(type) {
	case float64:
		return v == 0 || v == 1, true
	case string:
		normalized := strings.ToLower(strings.TrimSpace(v))
		switch normalized {
		case "0", "0000", "success", "ok", "一致", "匹配", "认证一致":
			return true, true
		case "1", "false", "fail", "failed", "不一致", "不匹配", "认证不一致":
			return false, true
		}
	}
	return false, false
}

func readString(fields map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key].(string); ok {
			return value
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

var _ RealNameVerifier = (*tencentRealNameVerifier)(nil)
var _ = (*conf.Data_RealNameVerifier)(nil)
