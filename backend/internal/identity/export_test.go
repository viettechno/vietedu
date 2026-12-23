package identity

import "context"

// CheckPassword, Hash and Matches expose the password code to its tests.
var CheckPassword = checkPassword

// Hash hashes password with new settings.
func Hash(ctx context.Context, password string) (string, error) {
	return newHasher().hash(ctx, password)
}

// Matches compares password with a stored hash.
func Matches(ctx context.Context, password, stored string) (bool, error) {
	return newHasher().matches(ctx, password, stored)
}
