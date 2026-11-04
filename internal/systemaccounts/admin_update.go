package systemaccounts

import (
	"context"
	"errors"
)

// UpdateAccountInput preserves omitted fields in an administrator account patch.
type UpdateAccountInput struct {
	DisplayName *string `json:"display_name"`
	Email       *string `json:"email"`
	Role        *Role   `json:"role"`
	Disabled    *bool   `json:"disabled"`
	Password    *string `json:"password"`
}

// UpdateAccount applies profile, access, and password changes in one transaction.
func (s *Service) UpdateAccount(ctx context.Context, actorToken, targetID string, input UpdateAccountInput) (Account, error) {
	profileSupplied := input.DisplayName != nil || input.Email != nil
	accessSupplied := input.Role != nil || input.Disabled != nil
	if !profileSupplied && !accessSupplied && input.Password == nil {
		return Account{}, ErrInvalidInput
	}
	profile := Profile{}
	if input.DisplayName != nil {
		profile.DisplayName = *input.DisplayName
	}
	if input.Email != nil {
		email, err := NormalizeEmail(*input.Email)
		if err != nil {
			return Account{}, err
		}
		profile.Email = email
	}
	if err := validateProfile(profile); err != nil {
		return Account{}, err
	}
	var role Role
	if input.Role != nil {
		role = *input.Role
		if role != RoleUser && role != RoleAdmin {
			return Account{}, ErrInvalidInput
		}
	}
	var disabled bool
	if input.Disabled != nil {
		disabled = *input.Disabled
	}
	var passwordHash string
	if input.Password != nil {
		var err error
		passwordHash, err = HashPassword(*input.Password)
		if err != nil {
			return Account{}, err
		}
	}
	var result Account
	err := s.repo.Transaction(ctx, func(tx Transaction) error {
		actor, err := s.authenticate(ctx, tx, actorToken, false, true)
		if err != nil {
			return err
		}
		target, err := tx.AccountByID(ctx, targetID)
		if err != nil {
			return err
		}
		before := target.Account
		if input.Email != nil {
			existing, err := accountByEmail(ctx, tx, profile.Email)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			if err == nil && existing.Account.ID != targetID {
				return ErrConflict
			}
			target.Account.Email = profile.Email
		}
		if input.DisplayName != nil {
			target.Account.DisplayName = profile.DisplayName
		}
		if input.Role != nil {
			target.Account.Role = role
		}
		if input.Disabled != nil {
			target.Account.Disabled = disabled
		}
		if before.Role == RoleAdmin && !before.Disabled && (target.Account.Role != RoleAdmin || target.Account.Disabled) {
			accounts, err := tx.Accounts(ctx)
			if err != nil {
				return err
			}
			active := 0
			for _, account := range accounts {
				if account.Role == RoleAdmin && !account.Disabled {
					active++
				}
			}
			if active <= 1 {
				return ErrFinalAdmin
			}
		}
		if input.Password != nil {
			target.PasswordHash = passwordHash
			target.Account.MustChangePassword = true
		}
		target.Account.UpdatedAt = s.now().UTC()
		if err := tx.SaveAccount(ctx, target); err != nil {
			return err
		}
		if input.Password != nil || before.Email != target.Account.Email || before.Role != target.Account.Role || before.Disabled != target.Account.Disabled {
			if err := tx.DeleteSessions(ctx, targetID); err != nil {
				return err
			}
		}
		if profileSupplied {
			if err := s.audit(ctx, tx, actor.Account.ID, targetID, "account.profile_updated"); err != nil {
				return err
			}
		}
		if input.Password != nil {
			if err := s.audit(ctx, tx, actor.Account.ID, targetID, "password.reset"); err != nil {
				return err
			}
		}
		if accessSupplied {
			if err := s.audit(ctx, tx, actor.Account.ID, targetID, "account.access_changed"); err != nil {
				return err
			}
		}
		result = target.Account
		return nil
	})
	if err != nil {
		return Account{}, err
	}
	return result, nil
}
