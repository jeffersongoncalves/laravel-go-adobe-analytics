// Package adobeanalytics is an Adobe Analytics 2.0 API client for Laravel for Go: report suites,
// dimensions, metrics, segments and reports. It authenticates with OAuth server-to-server
// credentials (client credentials against Adobe IMS), caching the token until shortly before it
// expires, or with a fixed access token.
package adobeanalytics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/httpclient"
)

// TokenCacheKey is the cache key of the fetched access token.
const TokenCacheKey = "adobe-analytics.access_token"

// APIError is a refused call (or token request): message, error_description or error, the HTTP
// status and the whole JSON body.
type APIError struct {
	Status  int
	Message string
	Body    map[string]any
}

func (e *APIError) Error() string { return "adobe analytics: " + e.Message }

// Result is an API answer.
type Result = map[string]any

// Config holds the package settings.
type Config struct {
	// ClientID is ADOBE_CLIENT_ID, also sent as x-api-key.
	ClientID string
	// ClientSecret is ADOBE_CLIENT_SECRET.
	ClientSecret string
	// CompanyID is ADOBE_COMPANY_ID, the global company id.
	CompanyID string
	// AccessToken is ADOBE_ACCESS_TOKEN: used instead of fetching one.
	AccessToken string
	// Scope is ADOBE_SCOPE.
	Scope string
	// TokenSafetyMargin is ADOBE_TOKEN_SAFETY_MARGIN (seconds), default 60: the cached token is
	// dropped this long before it expires.
	TokenSafetyMargin int
	APIURL            string
	TokenURL          string
}

// DefaultConfig is the config without env vars.
func DefaultConfig() Config {
	return Config{
		Scope:             "openid,AdobeID,additional_info.projectedProductContext,read_organizations,additional_info.roles",
		TokenSafetyMargin: 60,
		APIURL:            "https://analytics.adobe.io/api",
		TokenURL:          "https://ims-na1.adobelogin.com/ims/token/v3",
	}
}

// AdobeAnalytics is the API client.
type AdobeAnalytics struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. configure runs after the env vars.
func New(configure ...func(cfg *Config)) *AdobeAnalytics {
	cfg := DefaultConfig()
	for _, c := range configure {
		c(&cfg)
	}
	return &AdobeAnalytics{configure: configure, config: cfg}
}

// WithConfig returns a client for cfg (for use without registering the package).
func WithConfig(cfg Config) *AdobeAnalytics { return &AdobeAnalytics{config: cfg} }

// Register reads ADOBE_*.
func (a *AdobeAnalytics) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := DefaultConfig()
	cfg.ClientID = env.String("ADOBE_CLIENT_ID", "")
	cfg.ClientSecret = env.String("ADOBE_CLIENT_SECRET", "")
	cfg.CompanyID = env.String("ADOBE_COMPANY_ID", "")
	cfg.AccessToken = env.String("ADOBE_ACCESS_TOKEN", "")
	cfg.Scope = env.String("ADOBE_SCOPE", cfg.Scope)
	cfg.TokenSafetyMargin = env.Int("ADOBE_TOKEN_SAFETY_MARGIN", cfg.TokenSafetyMargin)
	for _, c := range a.configure {
		c(&cfg)
	}
	a.config = cfg
	app.Services(a)
	return nil
}

// From resolves the registered service.
func From(ctx context.Context) *AdobeAnalytics { return laravel.ServicesOf[*AdobeAnalytics](ctx) }

func decode(res *httpclient.Response, err error) (Result, error) {
	if err != nil {
		return nil, err
	}
	var body Result
	_ = json.Unmarshal(res.Body, &body)
	if res.Failed() {
		e := &APIError{Status: res.Status, Message: fmt.Sprintf("Adobe Analytics API error (HTTP %d).", res.Status), Body: body}
		for _, key := range []string{"message", "error_description", "error"} {
			if m, ok := body[key].(string); ok {
				e.Message = m
				break
			}
		}
		return nil, e
	}
	return body, nil
}

// Token returns the configured token, the cached one, or a fresh one from Adobe IMS (then cached).
func (a *AdobeAnalytics) Token(ctx context.Context) (string, error) {
	if a.config.AccessToken != "" {
		return a.config.AccessToken, nil
	}
	if token, ok, err := cache.Get[string](ctx, TokenCacheKey); err != nil {
		return "", err
	} else if ok && token != "" {
		return token, nil
	}
	body, err := decode(httpclient.Form(url.Values{
		"client_id":     {a.config.ClientID},
		"client_secret": {a.config.ClientSecret},
		"grant_type":    {"client_credentials"},
		"scope":         {a.config.Scope},
	}).Post(ctx, a.config.TokenURL))
	if err != nil {
		return "", err
	}
	token, _ := body["access_token"].(string)
	expiresIn, _ := body["expires_in"].(float64)
	if expiresIn > 10*86400 { // IMS v3 reports seconds; older endpoints used milliseconds.
		expiresIn /= 1000
	}
	ttl := max(int(expiresIn)-a.config.TokenSafetyMargin, 60)
	if err := cache.Put(ctx, TokenCacheKey, token, time.Duration(ttl)*time.Second); err != nil {
		return "", err
	}
	return token, nil
}

func (a *AdobeAnalytics) http(ctx context.Context) (*httpclient.Client, error) {
	token, err := a.Token(ctx)
	if err != nil {
		return nil, err
	}
	return httpclient.BaseURL(strings.TrimRight(a.config.APIURL, "/")+"/"+a.config.CompanyID).
		AcceptJSON().
		Token(token).
		Header("x-api-key", a.config.ClientID).
		Header("x-proxy-global-company-id", a.config.CompanyID).
		Timeout(60 * time.Second), nil
}

// Get reads a path.
func (a *AdobeAnalytics) Get(ctx context.Context, path string, query url.Values) (Result, error) {
	c, err := a.http(ctx)
	if err != nil {
		return nil, err
	}
	return decode(c.Query(query).Get(ctx, path))
}

// Post writes to a path.
func (a *AdobeAnalytics) Post(ctx context.Context, path string, body any) (Result, error) {
	c, err := a.http(ctx)
	if err != nil {
		return nil, err
	}
	return decode(c.JSON(body).Post(ctx, path))
}

// ReportSuites lists the report suites.
func (a *AdobeAnalytics) ReportSuites(ctx context.Context) (Result, error) {
	return a.Get(ctx, "/reportsuites", nil)
}

// Dimensions lists a report suite's dimensions.
func (a *AdobeAnalytics) Dimensions(ctx context.Context, rsid string) (Result, error) {
	return a.Get(ctx, "/dimensions", url.Values{"rsid": {rsid}})
}

// Metrics lists a report suite's metrics.
func (a *AdobeAnalytics) Metrics(ctx context.Context, rsid string) (Result, error) {
	return a.Get(ctx, "/metrics", url.Values{"rsid": {rsid}})
}

// Segments lists segments, of one report suite when rsid isn't empty.
func (a *AdobeAnalytics) Segments(ctx context.Context, rsid string) (Result, error) {
	var query url.Values
	if rsid != "" {
		query = url.Values{"rsid": {rsid}}
	}
	return a.Get(ctx, "/segments", query)
}

// RunReport runs a ranked report over whole days (2026-01-01 to 2026-01-31), e.g. metrics
// metrics/pageviews and dimension variables/page (empty for none).
func (a *AdobeAnalytics) RunReport(ctx context.Context, rsid, startDate, endDate string, metrics []string, dimension string) (Result, error) {
	ids := make([]map[string]string, len(metrics))
	for i, id := range metrics {
		ids[i] = map[string]string{"id": id}
	}
	body := map[string]any{
		"rsid": rsid,
		"globalFilters": []any{map[string]string{
			"type":      "dateRange",
			"dateRange": startDate + "T00:00:00/" + endDate + "T23:59:59",
		}},
		"metricContainer": map[string]any{"metrics": ids},
	}
	if dimension != "" {
		body["dimension"] = dimension
	}
	return a.Post(ctx, "/reports", body)
}
