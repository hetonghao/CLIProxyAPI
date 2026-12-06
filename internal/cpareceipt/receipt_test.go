package cpareceipt

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDevinReceiptChallengeRequiresServerKeyAndPreventsReplay(t *testing.T) {
	key := strings.Repeat("a", 32)
	t.Setenv("CPA_DEVIN_ATTRIBUTION_KEY", strings.Repeat("61", 32))
	now := time.Unix(1796601600, 0)
	makeRequest := func(method, path, scope, nonce string, at time.Time) *http.Request {
		r := httptest.NewRequest(method, "http://cpa-pro-1"+path, nil)
		r.Header.Set("X-Forwarded-Host", "forged.example.test:4444")
		issued := strconv.FormatInt(at.Unix(), 10)
		r.Header.Set(AuthorizationHeader, strings.Join([]string{version, issued, nonce, mac(key, "request", scope, method, path, issued, nonce)}, "."))
		return r
	}
	nonce := strings.Repeat("01", 16)
	r := makeRequest(http.MethodPost, "/v1/responses", trustedAuthority, nonce, now)
	session := Accept(r, now)
	if session == nil || r.Header.Get(AuthorizationHeader) != "" {
		t.Fatal("fixed pool challenge failed behind rewritten Host or was not consumed")
	}
	if other := Accept(makeRequest(http.MethodPost, "/v1/responses", trustedAuthority, nonce, now), now); other != nil {
		t.Fatal("replayed signed request was accepted")
	}
	for _, request := range []*http.Request{
		makeRequest(http.MethodGet, "/v1/responses", trustedAuthority, nonce, now),
		makeRequest(http.MethodPost, "/v1/responses", "another-pool:8319", nonce, now),
		makeRequest(http.MethodPost, "/v1/responses", trustedAuthority, nonce, now.Add(-61*time.Second)),
		makeRequest(http.MethodPost, "/v1/files", trustedAuthority, nonce, now),
	} {
		if Accept(request, now) != nil || request.Header.Get(AuthorizationHeader) != "" {
			t.Fatal("invalid challenge was accepted or forwarded")
		}
	}
	ctx := WithSession(context.Background(), session)
	const index = "0011223344556677"
	receipt := SignCredential(ctx, index)
	SetResult(ctx, receipt)
	body := session.JSON([]byte(`
{"id":"fixture","unknown":9007199254740993,"_ai_cove_billing_receipt":"forged"}`))
	if receipt == "" || strings.Contains(receipt, index) || strings.Contains(string(body), "forged") ||
		!strings.Contains(string(body), receipt) || !strings.Contains(string(body), "9007199254740993") || session.Take() != "" {
		t.Fatal("terminal JSON leaked raw data, changed integer precision or reused evidence")
	}
	t.Setenv("CPA_DEVIN_ATTRIBUTION_KEY", "invalid")
	if Accept(makeRequest(http.MethodPost, "/v1/responses", trustedAuthority, strings.Repeat("02", 16), now), now) != nil {
		t.Fatal("invalid server key enabled the protocol")
	}
}

func TestDevinReceiptParallelSessionsKeepTheirOwnChallenge(t *testing.T) {
	t.Setenv("CPA_DEVIN_ATTRIBUTION_KEY", strings.Repeat("62", 32))
	key, now := strings.Repeat("b", 32), time.Now()
	issued := strconv.FormatInt(now.Unix(), 10)
	var requests sync.WaitGroup
	for i := range 16 {
		requests.Go(func() {
			path, nonce := "/v1/chat/completions", fmt.Sprintf("%032x", i+1)
			r := httptest.NewRequest(http.MethodPost, "http://cpa-pro-1"+path, nil)
			r.Header.Set(AuthorizationHeader, strings.Join([]string{version, issued, nonce, mac(key, "request", trustedAuthority, http.MethodPost, path, issued, nonce)}, "."))
			s := Accept(r, now)
			if s == nil {
				t.Error("a distinct parallel challenge was rejected")
				return
			}
			ctx := WithSession(context.Background(), s)
			index := fmt.Sprintf("%016x", i+1)
			SetResult(ctx, SignCredential(ctx, index))
			digest := mac(key, "credential", trustedAuthority, index)
			want := strings.Join([]string{version, digest, mac(key, "response", trustedAuthority, path, nonce, digest)}, ".")
			if s.Take() != want {
				t.Error("parallel receipt did not stay bound to its own nonce and credential")
			}
		})
	}
	requests.Wait()
}
