package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/core"
)

type callerKey struct{}

func caller(ctx context.Context) *core.Caller {
	c, _ := ctx.Value(callerKey{}).(*core.Caller)
	return c
}

func bearer(hc huma.Context) string {
	kind, token, _ := strings.Cut(hc.Header("Authorization"), " ")
	if !strings.EqualFold(kind, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// same compares in constant time, and never matches an empty secret.
func same(got, secret string) bool {
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(secret))
	return secret != "" && subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// asCustomer lets in an API key, or the website and bot on behalf of a workspace. Everything needs
// an active plan unless the operation says it is open.
func asCustomer(rules *core.Core, secrets Secrets) func(huma.Context, func(huma.Context)) {
	return func(hc huma.Context, next func(huma.Context)) {
		who, err := identify(hc, rules, secrets)
		if err == nil {
			err = rules.Allow(hc.Context(), who, scope(hc.Operation()))
		}
		if err == nil && hc.Operation().Metadata["open"] != true {
			err = core.NeedPlan(who)
		}
		if err != nil {
			deny(hc, err)
			return
		}
		next(huma.WithValue(hc, callerKey{}, who))
	}
}

func identify(hc huma.Context, rules *core.Core, secrets Secrets) (*core.Caller, error) {
	token := bearer(hc)
	if !same(token, secrets.Internal) {
		return rules.EnterWithKey(hc.Context(), token)
	}
	if session := hc.Header("X-Session"); session != "" { // The website never says which workspace: the session does.
		return rules.EnterWithSession(hc.Context(), session)
	}
	workspace, err := uuid.Parse(strings.TrimPrefix(hc.Header("X-Workspace-Id"), "ws_"))
	source := hc.Header("X-Source")
	if err != nil || source != "web" && source != "telegram" {
		return nil, &core.Error{Code: core.InvalidRequest, Message: "X-Workspace-Id and X-Source are needed here."}
	}
	return rules.Enter(hc.Context(), workspace, source)
}

// needs marks which permission an operation asks for.
func needs(permission string) map[string]any { return map[string]any{"scope": permission} }

// open is needs, for the few operations that also work without a plan.
func open(permission string) map[string]any {
	return map[string]any{"scope": permission, "open": true}
}

func scope(op *huma.Operation) string {
	permission, _ := op.Metadata["scope"].(string)
	return permission
}

// withSecret guards a door with one shared secret.
func withSecret(secret string) func(huma.Context, func(huma.Context)) {
	return func(hc huma.Context, next func(huma.Context)) {
		if !same(bearer(hc), secret) {
			deny(hc, &core.Error{Code: core.InvalidKey, Message: "This address is private."})
			return
		}
		next(hc)
	}
}
