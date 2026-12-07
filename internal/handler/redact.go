package handler

import (
	"crypto/sha256"
	"encoding/hex"
)

// Sensitive template-context keys must never reach the journal (DynamoDB
// email-message-log, retained for JournalTTLDays) or the logs. A producer supplies
// context verbatim, so the handler is the right place to strip secrets before they are
// persisted — the producer can't forget it here.
//
// redactContextKeys is a code-level map of messageId -> context keys to redact. It is a
// guaranteed, always-applied baseline (no seed/ops dependency). A future enhancement may
// let a template's DynamoDB mapping carry an additional RedactContextKeys list that
// extends this; redactContext is written to accept that extra set so the upgrade is a
// one-line change.
//
// The canonical case: the CUA shell-account one-time code. account-verification-code's
// `code` context key is the plaintext OTP (auth-service#91); it is needed to RENDER the
// email but must never be journaled or logged.
var redactContextKeys = map[string][]string{
	"account-verification-code": {"code"},
}

// redactPlaceholder replaces a redacted value. We REPLACE rather than omit so journal
// rows still show which keys were supplied (useful for debugging) without revealing the
// value.
const redactPlaceholder = "[redacted]"

// redactContext returns a copy of ctx with every sensitive key for messageId replaced by
// redactPlaceholder. The original map is never mutated (it is still needed to render the
// email). extra lets a caller add keys beyond the static map (e.g. from a template
// mapping) — pass nil when there are none. If nothing is redacted it still returns a
// copy, so callers can always journal the result safely.
func redactContext(messageId string, ctx map[string]any, extra []string) map[string]any {
	if ctx == nil {
		return nil
	}
	sensitive := make(map[string]struct{})
	for _, k := range redactContextKeys[messageId] {
		sensitive[k] = struct{}{}
	}
	for _, k := range extra {
		sensitive[k] = struct{}{}
	}

	out := make(map[string]any, len(ctx))
	for k, v := range ctx {
		if _, ok := sensitive[k]; ok {
			out[k] = redactPlaceholder
		} else {
			out[k] = v
		}
	}
	return out
}

// hashForLog returns a short, non-reversible tag for a value we want to correlate in
// logs without printing it verbatim (e.g. the dedupe key, which for some producers could
// embed a secret). First 12 hex chars of SHA-256 — enough to correlate, not to recover.
func hashForLog(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}
