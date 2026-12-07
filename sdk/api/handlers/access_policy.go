package handlers

import (
	"context"
	"sync/atomic"
)

type accessAccountContextKey struct{}

// WithAccessAccountID attaches the authenticated account identifier to the
// request context so downstream model/provider policy checks can resolve it.
func WithAccessAccountID(ctx context.Context, accountID string) context.Context {
	if ctx == nil || accountID == "" {
		return ctx
	}
	return context.WithValue(ctx, accessAccountContextKey{}, accountID)
}

// AccessAccountIDFromContext returns the account identifier set by the auth layer.
func AccessAccountIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	accountID, _ := ctx.Value(accessAccountContextKey{}).(string)
	return accountID
}

// AccessPolicyEnforcer applies per-account provider/model restrictions resolved
// from the host application's account store. Implementations must be cheap; the
// request path calls them once per routed request.
type AccessPolicyEnforcer interface {
	// FilterProviders narrows the routable provider list; returning the input
	// unchanged means unrestricted.
	FilterProviders(ctx context.Context, accountID string, providers []string) []string
	// CheckModelAccess reports whether the account may use model on provider.
	CheckModelAccess(ctx context.Context, accountID, model, provider string) bool
}

// disabledAccessPolicyEnforcer is the stored value when no enforcer is registered.
type disabledAccessPolicyEnforcer struct{}

func (disabledAccessPolicyEnforcer) FilterProviders(_ context.Context, _ string, providers []string) []string {
	return providers
}
func (disabledAccessPolicyEnforcer) CheckModelAccess(context.Context, string, string, string) bool {
	return true
}

var accessPolicyEnforcer atomic.Value // stores AccessPolicyEnforcer

// SetAccessPolicyEnforcer registers the per-account policy enforcer. Pass nil to clear.
func SetAccessPolicyEnforcer(enforcer AccessPolicyEnforcer) {
	if enforcer == nil {
		accessPolicyEnforcer.Store(disabledAccessPolicyEnforcer{})
		return
	}
	accessPolicyEnforcer.Store(enforcer)
}

func currentAccessPolicyEnforcer() AccessPolicyEnforcer {
	value := accessPolicyEnforcer.Load()
	if value == nil {
		return disabledAccessPolicyEnforcer{}
	}
	enforcer, _ := value.(AccessPolicyEnforcer)
	if enforcer == nil {
		return disabledAccessPolicyEnforcer{}
	}
	return enforcer
}

// accountPolicyProviders filters the provider list when an account policy applies.
func accountPolicyProviders(ctx context.Context, providers []string) []string {
	accountID := AccessAccountIDFromContext(ctx)
	if accountID == "" || len(providers) == 0 {
		return providers
	}
	return currentAccessPolicyEnforcer().FilterProviders(ctx, accountID, providers)
}

// accountPolicyAllows reports whether the account policy permits model on provider.
func accountPolicyAllows(ctx context.Context, model, provider string) bool {
	accountID := AccessAccountIDFromContext(ctx)
	if accountID == "" {
		return true
	}
	return currentAccessPolicyEnforcer().CheckModelAccess(ctx, accountID, model, provider)
}
