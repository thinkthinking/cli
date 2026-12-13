// Package zenmux shares public catalog downloads between client integrations.
package zenmux

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/thinkthinking/cli/internal/core/output"
)

func DownloadPublic(ctx context.Context, url string) ([]byte, error) {
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) >= 10 {
			return errors.New("unsafe redirect or too many redirects")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, output.Newf(output.CodeNetworkError, "could not download %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, output.Newf(output.CodeNetworkError, "could not download %s: HTTP %d", url, resp.StatusCode)
	}
	const limit = 8 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(b) > limit {
		return nil, output.New(output.CodeNetworkError, "model response was unreadable or exceeded 8 MiB")
	}
	return b, nil
}
