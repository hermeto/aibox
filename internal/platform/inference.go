package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// waitInference polls the gateway's /models until it answers 200 and lists every expected
// model (any model when expect is empty). Argo CD reports an Application Healthy before the
// gateway route and the model endpoints serve traffic, so without this wait the first
// request after `aibox up` can fail with HTTP 500.
func (l *Local) waitInference(ctx context.Context, apiKey string, expect []string) error {
	base := l.InferenceURL
	if base == "" {
		base = LocalEndpoints[0].URL
	}
	client := l.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	url := strings.TrimRight(base, "/") + "/models"
	l.logf("Waiting for the inference endpoint %s to list the profile's models", url)
	for {
		reason := probeModels(ctx, client, url, apiKey, expect)
		if reason == "" {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for the inference endpoint %s (last: %s): %w", url, reason, ctx.Err())
		case <-time.After(l.gitops().poll()):
		}
	}
}

// probeModels returns "" when url lists every expected model, otherwise why it does not.
func probeModels(ctx context.Context, client *http.Client, url, apiKey string, expect []string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err.Error()
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err.Error()
	}
	if resp.StatusCode != http.StatusOK {
		body := strings.TrimSpace(string(data))
		if len(body) > 200 {
			body = body[:200] + "…"
		}
		return fmt.Sprintf("HTTP %d %s", resp.StatusCode, body)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return "invalid JSON: " + err.Error()
	}
	listed := map[string]bool{}
	for _, d := range list.Data {
		listed[d.ID] = true
	}
	if len(listed) == 0 {
		return "no models listed"
	}
	var missing []string
	for _, m := range expect {
		if !listed[m] {
			missing = append(missing, m)
		}
	}
	if len(missing) > 0 {
		return "not listed yet: " + strings.Join(missing, ", ")
	}
	return ""
}
