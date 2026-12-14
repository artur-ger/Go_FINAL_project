package gateway

import "context"

type ctxKey string

const userIDKey ctxKey = "userID"

func withUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

func userID(r interface{ Context() context.Context }) string {
	v, _ := r.Context().Value(userIDKey).(string)
	return v
}
