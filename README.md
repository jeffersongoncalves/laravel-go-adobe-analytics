![Laravel Go Adobe Analytics](banners/laravel-go-adobe-analytics.png)

# Laravel Go Adobe Analytics

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-adobe-analytics?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-adobe-analytics/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-adobe-analytics/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-adobe-analytics/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-adobe-analytics?style=flat-square)](LICENSE.md)

Adobe Analytics 2.0 API client for [Laravel for Go](https://go.laravel.com): report suites, dimensions, metrics, segments and reports.

It authenticates with OAuth server-to-server credentials (client credentials against Adobe IMS) and keeps the token in the application cache until shortly before it expires, or uses a fixed access token.

Go port of [jeffersongoncalves/laravel-adobe-analytics](https://github.com/jeffersongoncalves/laravel-adobe-analytics). A refused call (or token request) is a `*adobeanalytics.APIError` with the body's `message`, `error_description` or `error`, the status and the whole body.

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-adobe-analytics
```

```go
import adobe "github.com/jeffersongoncalves/laravel-go-adobe-analytics"

laravel.Options{
	Packages: []laravel.Package{adobe.New()},
}
```

## Configuration

| Env | Default | Meaning |
|---|---|---|
| `ADOBE_CLIENT_ID` | | OAuth client id, also sent as `x-api-key` |
| `ADOBE_CLIENT_SECRET` | | OAuth client secret |
| `ADOBE_COMPANY_ID` | | Global company id |
| `ADOBE_ACCESS_TOKEN` | | Use this token instead of fetching one |
| `ADOBE_SCOPE` | `openid,AdobeID,...` | Token scope |
| `ADOBE_TOKEN_SAFETY_MARGIN` | `60` | Seconds before expiry the cached token is dropped |

## Usage

```go
a := adobe.From(r)

suites, err := a.ReportSuites(r)
a.Dimensions(r, "rs1")
a.Metrics(r, "rs1")
a.Segments(r, "rs1") // "" for every report suite

report, err := a.RunReport(r, "rs1", "2026-01-01", "2026-01-31",
	[]string{"metrics/pageviews", "metrics/visits"}, "variables/page")

// Anything else
result, err := a.Get(r, "/calculatedmetrics", nil)
```

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
