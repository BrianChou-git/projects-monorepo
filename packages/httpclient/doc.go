// Package httpclient provides a shared HTTP client with retry, timeout, and
// rate-limit primitives, intended for use across all apps in the monorepo.
//
// TODO(M1): implement retrying http.Client wrapper with golang.org/x/time/rate.
package httpclient
