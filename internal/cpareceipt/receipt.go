package cpareceipt

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
)

const (
	AuthorizationHeader = "X-AI-Cove-Billing-Authorization"
	Field               = "_ai_cove_billing_receipt"
	SSEPrefix           = ": ai-cove-billing-receipt "
	version             = "1"
	trustedAuthority    = "cpa-pro-1:8319"
)

type contextKey struct{}

type Session struct {
	key, authority, path, nonce string
	mu                          sync.Mutex
	receipt                     string
}

var usedChallenges = struct {
	sync.Mutex
	expires map[string]int64
	nextGC  int64
}{expires: make(map[string]int64)}

func Begin(req *http.Request) *http.Request {
	if session := Accept(req, time.Now()); session != nil {
		return req.WithContext(WithSession(req.Context(), session))
	}
	return req
}

func Accept(req *http.Request, now time.Time) *Session {
	values := req.Header.Values(AuthorizationHeader)
	req.Header.Del(AuthorizationHeader)
	value := strings.TrimSpace(os.Getenv("CPA_DEVIN_ATTRIBUTION_KEY"))
	if len(value) < 64 || len(value) > 128 || value != strings.ToLower(value) {
		return nil
	}
	decoded, err := hex.DecodeString(value)
	if err != nil {
		return nil
	}
	key := string(decoded)
	if key == "" || len(values) != 1 || req.Method != http.MethodPost {
		return nil
	}
	path := req.URL.EscapedPath()
	if path != "/v1/responses" && path != "/v1/chat/completions" {
		return nil
	}
	parts := strings.Split(values[0], ".")
	if len(parts) != 4 || parts[0] != version || !validHex(parts[2], 16) || !validHex(parts[3], 32) {
		return nil
	}
	issued, err := strconv.ParseInt(parts[1], 10, 64)
	at := now.Unix()
	if err != nil || parts[1] != strconv.FormatInt(issued, 10) || issued < at-60 || issued > at+5 {
		return nil
	}
	expected := mac(key, "request", trustedAuthority, http.MethodPost, path, parts[1], parts[2])
	if !hmac.Equal([]byte(expected), []byte(parts[3])) || !rememberChallenge(parts[3], issued+60, at) {
		return nil
	}
	return &Session{key: key, authority: trustedAuthority, path: path, nonce: parts[2]}
}

func rememberChallenge(signature string, expiry, now int64) bool {
	usedChallenges.Lock()
	defer usedChallenges.Unlock()
	if now >= usedChallenges.nextGC {
		for challenge, until := range usedChallenges.expires {
			if until < now {
				delete(usedChallenges.expires, challenge)
			}
		}
		usedChallenges.nextGC = now + 5
	}
	if usedChallenges.expires[signature] >= now || len(usedChallenges.expires) >= 65536 {
		return false
	}
	usedChallenges.expires[signature] = expiry
	return true
}

func WithSession(ctx context.Context, session *Session) context.Context {
	if session == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, session)
}

func FromContext(ctx context.Context) *Session {
	session, _ := ctx.Value(contextKey{}).(*Session)
	return session
}

func SignCredential(ctx context.Context, authIndex string) string {
	s := FromContext(ctx)
	if s == nil || !validHex(authIndex, 8) {
		return ""
	}
	digest := mac(s.key, "credential", s.authority, authIndex)
	return strings.Join([]string{version, digest, mac(s.key, "response", s.authority, s.path, s.nonce, digest)}, ".")
}

func SetResult(ctx context.Context, receipt string) {
	if s := FromContext(ctx); s != nil {
		s.mu.Lock()
		s.receipt = receipt
		s.mu.Unlock()
	}
}

func (s *Session) Take() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	value := s.receipt
	s.receipt = ""
	return value
}

func (s *Session) JSON(body []byte) []byte {
	if s == nil && !strings.Contains(string(body), Field) && !strings.Contains(string(body), "\\u") {
		return body
	}
	if !ojson.ValidBytes(body) || !strings.HasPrefix(strings.TrimSpace(string(body)), "{") {
		return body
	}
	doc := ojson.NewDoc(body)
	if doc.Get(Field).Exists() {
		count := 0
		ojson.ParseBytes(body).ForEach(func(key, _ ojson.Result) bool {
			if key.String() == Field {
				count++
			}
			return count < 2
		})
		if count != 1 || doc.Delete(Field) != nil || doc.Get(Field).Exists() {
			var fields map[string]json.RawMessage
			if json.Unmarshal(body, &fields) == nil && fields != nil {
				delete(fields, Field)
				if clean, err := json.Marshal(fields); err == nil {
					return clean
				}
			}
			return body
		}
	}
	if value := s.Take(); value != "" {
		_ = doc.Set(Field, value)
	}
	return doc.Bytes()
}

func StripJSON(body []byte) []byte {
	return (*Session)(nil).JSON(body)
}

func FilterComments(frame []byte) []byte {
	if !strings.Contains(string(frame), SSEPrefix) {
		return frame
	}
	lines := strings.SplitAfter(string(frame), "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), SSEPrefix) {
			kept = append(kept, line)
		}
	}
	return []byte(strings.Join(kept, ""))
}

func validHex(value string, size int) bool {
	if len(value) != size*2 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func mac(key string, fields ...string) string {
	h := hmac.New(sha256.New, []byte(key))
	_, _ = h.Write([]byte("ai-cove-cpa-receipt-v1\x00" + strings.Join(fields, "\x00")))
	return hex.EncodeToString(h.Sum(nil))
}
