package certsvc

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var challengeCheck = defaultChallengeCheck

func defaultChallengeCheck(ctx context.Context, domain string) string {
	if domain == "" || strings.ContainsAny(domain, "/\\ \t") {
		return "other:Invalid domain or IP"
	}
	url := "http://" + domain + "/.well-known/acme-challenge/test-challenge"
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return "failed"
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return "failed"
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			return
		}
	}()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	text := string(body)
	switch resp.StatusCode {
	case http.StatusOK:
		if text == "Success" {
			return "ok"
		}
		return "wrong-data"
	case http.StatusNotFound:
		return "404"
	case 0:
		return "no-host"
	default:
		return fmt.Sprintf("other:%d", resp.StatusCode)
	}
}
