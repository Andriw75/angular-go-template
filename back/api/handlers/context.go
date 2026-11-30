package handlers

import (
	"context"

	"back/infrastructure/auth"
)

type contextKey string

const claimsKey contextKey = "claims"
const requestMetaKey contextKey = "request_meta"

// RequestMeta permite que middlewares externos (auditoría) reciban datos que
// descubre el middleware de autenticación, sin acoplar los paquetes.
type RequestMeta struct {
	UserID int64
}

func WithRequestMeta(ctx context.Context) (context.Context, *RequestMeta) {
	meta := &RequestMeta{}
	return context.WithValue(ctx, requestMetaKey, meta), meta
}

func RequestMetaFrom(ctx context.Context) *RequestMeta {
	meta, _ := ctx.Value(requestMetaKey).(*RequestMeta)
	return meta
}

func WithClaims(ctx context.Context, claims *auth.Claims) context.Context {
	return context.WithValue(ctx, claimsKey, claims)
}

func GetClaims(ctx context.Context) *auth.Claims {
	claims, _ := ctx.Value(claimsKey).(*auth.Claims)
	return claims
}
