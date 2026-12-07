package cpareceipt

import (
	"strings"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
)

const (
	AuthorizationHeader = "X-AI-Cove-Billing-Authorization"
	Field               = "_ai_cove_billing_receipt"
	SSEPrefix           = ": ai-cove-billing-receipt "
)

func StripJSON(body []byte) []byte {
	if !strings.Contains(string(body), Field) && !strings.Contains(string(body), "\\u") {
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
	return doc.Bytes()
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
