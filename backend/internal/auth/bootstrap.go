package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

func EnsureAdmin(ctx context.Context, st *store.Store, login, password, timezone string) (bool, error) {
	exists, err := st.AdminExists(ctx)
	if err != nil {
		return false, fmt.Errorf("check admin: %w", err)
	}
	if exists || login == "" || password == "" {
		return false, nil
	}
	if err := ValidatePassword(password); err != nil {
		return false, fmt.Errorf("ADMIN_PASSWORD: %w", err)
	}
	hash, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	_, err = st.CreateUser(ctx, store.NewUser{
		Login:        login,
		Name:         login,
		PasswordHash: hash,
		Role:         store.RoleAdmin,
		Timezone:     timezone,
	})
	if errors.Is(err, store.ErrLoginTaken) {
		return false, fmt.Errorf("user %q already exists and is not an admin", login)
	}
	if err != nil {
		return false, fmt.Errorf("create admin: %w", err)
	}
	return true, nil
}
