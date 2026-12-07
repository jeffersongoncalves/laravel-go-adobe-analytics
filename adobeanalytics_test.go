package adobeanalytics_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	adobe "github.com/jeffersongoncalves/laravel-go-adobe-analytics"
)

func newApp(t *testing.T, token string) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{adobe.New()}}, laraveltest.Env(map[string]string{
		"ADOBE_CLIENT_ID":     "cid",
		"ADOBE_CLIENT_SECRET": "secret",
		"ADOBE_COMPANY_ID":    "acme0",
		"ADOBE_ACCESS_TOKEN":  token,
	}))
	return client, httpclienttest.New(client)
}

func TestFetchesAndCachesTheToken(t *testing.T) {
	client, fake := newApp(t, "")
	fake.Respond("ims-na1.adobelogin.com/*", httpclienttest.JSON(map[string]any{"access_token": "tok", "expires_in": 86399}))
	fake.Respond("analytics.adobe.io/*", httpclienttest.JSON(map[string]any{"content": []any{}}))
	ctx := client.Context()
	a := adobe.From(ctx)
	if _, err := a.ReportSuites(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunReport(ctx, "rs1", "2026-01-01", "2026-01-31", []string{"metrics/pageviews"}, "variables/page"); err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if len(sent) != 3 {
		t.Fatalf("sent %d requests, want 3 (one token request, then cached)", len(sent))
	}
	if !strings.HasPrefix(sent[0].URL, "https://ims-na1.adobelogin.com/ims/token/v3") || !strings.Contains(string(sent[0].Body), "grant_type=client_credentials") {
		t.Errorf("token = %s %s", sent[0].URL, sent[0].Body)
	}
	if sent[1].URL != "https://analytics.adobe.io/api/acme0/reportsuites" {
		t.Errorf("url = %s", sent[1].URL)
	}
	for k, v := range map[string]string{"Authorization": "Bearer tok", "X-Api-Key": "cid", "X-Proxy-Global-Company-Id": "acme0"} {
		if got := sent[1].Header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	var body struct {
		GlobalFilters   []struct{ DateRange string } `json:"globalFilters"`
		MetricContainer struct {
			Metrics []struct{ ID string }
		} `json:"metricContainer"`
		Dimension string
	}
	if err := json.Unmarshal(sent[2].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.GlobalFilters[0].DateRange != "2026-01-01T00:00:00/2026-01-31T23:59:59" ||
		body.MetricContainer.Metrics[0].ID != "metrics/pageviews" || body.Dimension != "variables/page" {
		t.Errorf("report = %s", sent[2].Body)
	}
}

func TestFixedTokenAndErrors(t *testing.T) {
	client, fake := newApp(t, "fixed")
	fake.Respond("*", httpclienttest.JSON(map[string]any{"error_description": "Insufficient permissions"}).WithStatus(403))
	ctx := client.Context()
	var apiErr *adobe.APIError
	if _, err := adobe.From(ctx).Segments(ctx, "rs1"); !errors.As(err, &apiErr) || apiErr.Status != 403 || apiErr.Message != "Insufficient permissions" {
		t.Errorf("segments = %v", err)
	}
	sent := fake.Sent()
	if len(sent) != 1 || sent[0].Header.Get("Authorization") != "Bearer fixed" {
		t.Errorf("sent = %d, no token request expected", len(sent))
	}
}
