package httpclient

import (
	"net/http"
	"testing"
)

// TestNew_DisableHTTP2_StripsH2 verifies that DisableHTTP2:true produces a
// *http.Transport with an empty (non-nil) TLSNextProto map — the mechanism
// that strips h2 from TLS ALPN negotiation.
func TestNew_DisableHTTP2_StripsH2(t *testing.T) {
	c := New(Config{DisableHTTP2: true})

	tr, ok := c.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport type: got %T, want *http.Transport", c.http.Transport)
	}
	if tr.TLSNextProto == nil {
		t.Fatal("TLSNextProto is nil; expected empty non-nil map to disable h2")
	}
	if len(tr.TLSNextProto) != 0 {
		t.Fatalf("TLSNextProto has %d entries; expected empty map", len(tr.TLSNextProto))
	}
}

// TestNew_HTTP2Default_UsesNilTransport verifies that the zero-value Config
// leaves Transport nil so the default http.DefaultTransport (with HTTP/2) is used.
func TestNew_HTTP2Default_UsesNilTransport(t *testing.T) {
	c := New(Config{})

	if c.http.Transport != nil {
		t.Fatalf("Transport: got %T, want nil (http.DefaultTransport)", c.http.Transport)
	}
}

// TestNew_DisableHTTP2_TLSConfig verifies that the forced-HTTP/1.1 transport
// carries a non-nil TLSClientConfig so TLS settings can be extended later.
func TestNew_DisableHTTP2_TLSConfig(t *testing.T) {
	c := New(Config{DisableHTTP2: true})

	tr := c.http.Transport.(*http.Transport)
	if tr.TLSClientConfig == nil {
		t.Fatal("TLSClientConfig is nil; expected non-nil *tls.Config")
	}
}
