package systemaccounts

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// UserKeyPrefix marks proxy API keys managed by system accounts.
const UserKeyPrefix = "cpa-uk-"

// HashUserKey returns the persisted digest for a raw user key token.
func HashUserKey(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// NewUserKeyToken generates a raw key token; only HashUserKey may be stored.
func NewUserKeyToken() (string, error) {
	token, _, err := newToken()
	if err != nil {
		return "", err
	}
	return UserKeyPrefix + token, nil
}

func scanUserKey(row pgx.Row) (UserKey, error) {
	var k UserKey
	var lastUsed *time.Time
	err := row.Scan(&k.ID, &k.AccountID, &k.Name, &k.KeyPrefix, &k.CreatedAt, &lastUsed, &k.Disabled)
	k.LastUsedAt = lastUsed
	return k, mapDatabaseError(err)
}

const userKeyColumns = `id::text,account_id::text,name,key_prefix,created_at,last_used_at,disabled`

// ListUserKeys returns keys owned by an account, newest first.
func (r *PostgresRepository) ListUserKeys(ctx context.Context, accountID string) ([]UserKey, error) {
	if !validID(accountID) {
		return nil, ErrNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT `+userKeyColumns+` FROM system_user_keys WHERE account_id=$1 ORDER BY created_at DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := make([]UserKey, 0)
	for rows.Next() {
		k, err := scanUserKey(rows)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// CreateUserKey stores a new key for an account that must be active.
// It returns the raw token exactly once; callers must not persist it.
func (r *PostgresRepository) CreateUserKey(ctx context.Context, accountID, name, createdBy string) (UserKey, string, error) {
	if !validID(accountID) || len(name) > 120 || strings.ContainsAny(name, "\x00\r\n") {
		return UserKey{}, "", ErrInvalidInput
	}
	token, err := NewUserKeyToken()
	if err != nil {
		return UserKey{}, "", err
	}
	key := UserKey{ID: uuid.NewString(), AccountID: accountID, Name: strings.TrimSpace(name), KeyPrefix: token[:len(UserKeyPrefix)+8], CreatedAt: time.Now().UTC()}
	var status AccountStatus
	var disabled bool
	err = r.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT status,disabled FROM system_accounts WHERE id=$1`, accountID).Scan(&status, &disabled); err != nil {
			return mapDatabaseError(err)
		}
		if status != StatusActive || disabled {
			return ErrForbidden
		}
		_, err := tx.Exec(ctx, `INSERT INTO system_user_keys(id,account_id,name,key_hash,key_prefix,created_at) VALUES($1,$2,$3,$4,$5,$6)`, key.ID, key.AccountID, key.Name, HashUserKey(token), key.KeyPrefix, key.CreatedAt)
		return mapDatabaseError(err)
	})
	if err != nil {
		return UserKey{}, "", err
	}
	return key, token, nil
}

// DeleteUserKey removes a key owned by the account or by an administrator.
func (r *PostgresRepository) DeleteUserKey(ctx context.Context, accountID, keyID string, admin bool) error {
	if !validID(accountID) || !validID(keyID) {
		return ErrNotFound
	}
	return r.withTx(ctx, func(tx pgx.Tx) error {
		var owner string
		if err := tx.QueryRow(ctx, `SELECT account_id::text FROM system_user_keys WHERE id=$1`, keyID).Scan(&owner); err != nil {
			return mapDatabaseError(err)
		}
		if owner != accountID && !admin {
			return ErrForbidden
		}
		tag, err := tx.Exec(ctx, `DELETE FROM system_user_keys WHERE id=$1`, keyID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		return nil
	})
}

// AuthenticateUserKey resolves a raw key token to its account and access rules.
// Any bearer token is a candidate: lookups are digest-based, so tokens that
// were never issued simply miss.
func (r *PostgresRepository) AuthenticateUserKey(ctx context.Context, token string) (UserKeyCredential, error) {
	var cred UserKeyCredential
	if token == "" {
		return cred, ErrNotFound
	}
	err := r.pool.QueryRow(ctx, `SELECT k.id::text,k.account_id::text,k.name,k.key_prefix,k.created_at,k.last_used_at,k.disabled,a.group_name,a.status,a.disabled FROM system_user_keys k JOIN system_accounts a ON a.id=k.account_id WHERE k.key_hash=$1 AND k.disabled=false`, HashUserKey(token)).
		Scan(&cred.Key.ID, &cred.Key.AccountID, &cred.Key.Name, &cred.Key.KeyPrefix, &cred.Key.CreatedAt, &cred.Key.LastUsedAt, &cred.Key.Disabled, &cred.Group, &cred.Status, &cred.Disabled)
	if err != nil {
		return cred, mapDatabaseError(err)
	}
	cred.AccountID = cred.Key.AccountID
	go func() {
		_, _ = r.pool.Exec(context.Background(), `UPDATE system_user_keys SET last_used_at=now() WHERE id=$1`, cred.Key.ID)
	}()
	return cred, nil
}

// SetAccountStatus updates approval status; only active accounts may hold keys.
func (r *PostgresRepository) SetAccountStatus(ctx context.Context, accountID string, status AccountStatus, group string) error {
	if !validID(accountID) || (status != StatusPending && status != StatusActive) {
		return ErrInvalidInput
	}
	if len(group) > 64 || strings.ContainsAny(group, "\x00\r\n ") {
		return ErrInvalidInput
	}
	tag, err := r.pool.Exec(ctx, `UPDATE system_accounts SET status=$2,group_name=$3,updated_at=now() WHERE id=$1`, accountID, status, strings.ToLower(strings.TrimSpace(group)))
	if err != nil {
		return mapDatabaseError(err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func scanPolicy(row pgx.Row, p *AccessPolicy) error {
	var providers, models string
	err := row.Scan(&p.ID, &p.SubjectType, &p.SubjectID, &providers, &models, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return mapDatabaseError(err)
	}
	if providers != "" {
		if err := json.Unmarshal([]byte(providers), &p.AllowedProviders); err != nil {
			return ErrInvalidInput
		}
	}
	if models != "" {
		if err := json.Unmarshal([]byte(models), &p.AllowedModels); err != nil {
			return ErrInvalidInput
		}
	}
	return nil
}

const policyColumns = `id::text,subject_type,subject_id,allowed_providers,allowed_models,created_by,created_at,updated_at`

// ListAccessPolicies returns policies applying to an account (direct + group).
func (r *PostgresRepository) ListAccessPolicies(ctx context.Context, accountID, group string) ([]AccessPolicy, error) {
	if !validID(accountID) {
		return nil, ErrNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT `+policyColumns+` FROM system_access_policies WHERE (subject_type='account' AND subject_id=$1) OR (subject_type='group' AND subject_id=$2) ORDER BY subject_type`, accountID, strings.ToLower(strings.TrimSpace(group)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	policies := make([]AccessPolicy, 0)
	for rows.Next() {
		var p AccessPolicy
		if err := scanPolicy(rows, &p); err != nil {
			return nil, err
		}
		policies = append(policies, p)
	}
	return policies, rows.Err()
}

// ListAllAccessPolicies returns every stored policy for administration.
func (r *PostgresRepository) ListAllAccessPolicies(ctx context.Context) ([]AccessPolicy, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+policyColumns+` FROM system_access_policies ORDER BY subject_type,subject_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	policies := make([]AccessPolicy, 0)
	for rows.Next() {
		var p AccessPolicy
		if err := scanPolicy(rows, &p); err != nil {
			return nil, err
		}
		policies = append(policies, p)
	}
	return policies, rows.Err()
}

// UpsertAccessPolicy creates or replaces the policy for a subject.
func (r *PostgresRepository) UpsertAccessPolicy(ctx context.Context, subjectType, subjectID string, providers, models []string, actorID string) (AccessPolicy, error) {
	if subjectType != "account" && subjectType != "group" {
		return AccessPolicy{}, ErrInvalidInput
	}
	subjectID = strings.ToLower(strings.TrimSpace(subjectID))
	if subjectType == "account" {
		if !validID(subjectID) {
			return AccessPolicy{}, ErrInvalidInput
		}
	} else if subjectID == "" || len(subjectID) > 64 {
		return AccessPolicy{}, ErrInvalidInput
	}
	providers = cleanPolicyList(providers, 200)
	models = cleanPolicyList(models, 500)
	providersJSON, err := json.Marshal(providers)
	if err != nil {
		return AccessPolicy{}, err
	}
	modelsJSON, err := json.Marshal(models)
	if err != nil {
		return AccessPolicy{}, err
	}
	now := time.Now().UTC()
	policy := AccessPolicy{ID: uuid.NewString(), SubjectType: subjectType, SubjectID: subjectID, AllowedProviders: providers, AllowedModels: models, CreatedBy: actorID, CreatedAt: now, UpdatedAt: now}
	err = r.withTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO system_access_policies(id,subject_type,subject_id,allowed_providers,allowed_models,created_by,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(subject_type,subject_id) DO UPDATE SET allowed_providers=EXCLUDED.allowed_providers,allowed_models=EXCLUDED.allowed_models,created_by=EXCLUDED.created_by,updated_at=EXCLUDED.updated_at`, policy.ID, subjectType, subjectID, string(providersJSON), string(modelsJSON), actorID, now, now)
		return mapDatabaseError(err)
	})
	if err != nil {
		return AccessPolicy{}, err
	}
	// Fetch the persisted row id for stable responses.
	var persisted AccessPolicy
	err = r.pool.QueryRow(ctx, `SELECT `+policyColumns+` FROM system_access_policies WHERE subject_type=$1 AND subject_id=$2`, subjectType, subjectID).Scan(&persisted.ID, &persisted.SubjectType, &persisted.SubjectID, new(string), new(string), &persisted.CreatedBy, &persisted.CreatedAt, &persisted.UpdatedAt)
	if err == nil {
		persisted.AllowedProviders, persisted.AllowedModels = providers, models
		return persisted, nil
	}
	policy.ID = uuid.NewString()
	return policy, nil
}

// DeleteAccessPolicy removes a subject policy; deleting nothing is not an error.
func (r *PostgresRepository) DeleteAccessPolicy(ctx context.Context, subjectType, subjectID string) error {
	if subjectType != "account" && subjectType != "group" {
		return ErrInvalidInput
	}
	subjectID = strings.ToLower(strings.TrimSpace(subjectID))
	tag, err := r.pool.Exec(ctx, `DELETE FROM system_access_policies WHERE subject_type=$1 AND subject_id=$2`, subjectType, subjectID)
	if err != nil {
		return mapDatabaseError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func cleanPolicyList(values []string, max int) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || len(value) > 200 || strings.ContainsAny(value, "\x00\r\n") {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
		if len(out) >= max {
			break
		}
	}
	return out
}

// AccessEnforcer resolves per-account provider/model rules with a short cache.
type AccessEnforcer struct {
	repo  *PostgresRepository
	mu    sync.Mutex
	cache map[string]accessRulesEntry
}

type accessRulesEntry struct {
	rules     accessRules
	expiresAt time.Time
}

type accessRules struct {
	providers []string
	models    []string
}

// NewAccessEnforcer builds the request-path policy checker.
func NewAccessEnforcer(repo *PostgresRepository) *AccessEnforcer {
	return &AccessEnforcer{repo: repo, cache: make(map[string]accessRulesEntry)}
}

func (e *AccessEnforcer) rulesFor(ctx context.Context, accountID string) (accessRules, error) {
	if e == nil || e.repo == nil {
		return accessRules{}, nil
	}
	e.mu.Lock()
	if entry, ok := e.cache[accountID]; ok && time.Now().Before(entry.expiresAt) {
		rules := entry.rules
		e.mu.Unlock()
		return rules, nil
	}
	e.mu.Unlock()
	var group string
	var status AccountStatus
	var disabled bool
	err := e.repo.pool.QueryRow(ctx, `SELECT group_name,status,disabled FROM system_accounts WHERE id=$1`, accountID).Scan(&group, &status, &disabled)
	if err != nil {
		return accessRules{}, mapDatabaseError(err)
	}
	rules := accessRules{}
	if status == StatusActive && !disabled {
		policies, err := e.repo.ListAccessPolicies(ctx, accountID, group)
		if err != nil {
			return accessRules{}, err
		}
		providerSet := map[string]struct{}{}
		modelSet := map[string]struct{}{}
		providerRestricted, modelRestricted := false, false
		for _, policy := range policies {
			if len(policy.AllowedProviders) > 0 {
				providerRestricted = true
				for _, p := range policy.AllowedProviders {
					providerSet[p] = struct{}{}
				}
			}
			if len(policy.AllowedModels) > 0 {
				modelRestricted = true
				for _, m := range policy.AllowedModels {
					modelSet[m] = struct{}{}
				}
			}
		}
		if providerRestricted {
			for p := range providerSet {
				rules.providers = append(rules.providers, p)
			}
		}
		if modelRestricted {
			for m := range modelSet {
				rules.models = append(rules.models, m)
			}
		}
	}
	e.mu.Lock()
	e.cache[accountID] = accessRulesEntry{rules: rules, expiresAt: time.Now().Add(30 * time.Second)}
	e.mu.Unlock()
	return rules, nil
}

// FilterProviders narrows the routable provider list to the account's allow-list.
func (e *AccessEnforcer) FilterProviders(ctx context.Context, accountID string, providers []string) []string {
	rules, err := e.rulesFor(ctx, accountID)
	if err != nil || len(rules.providers) == 0 {
		return providers
	}
	allowed := make(map[string]struct{}, len(rules.providers))
	for _, p := range rules.providers {
		allowed[p] = struct{}{}
	}
	out := make([]string, 0, len(providers))
	for _, p := range providers {
		name := strings.ToLower(strings.TrimSpace(p))
		if _, ok := allowed[name]; ok {
			out = append(out, p)
		}
	}
	return out
}

// CheckModelAccess reports whether the account may use model on provider.
// An empty provider skips the provider dimension; unrestricted rules allow all.
func (e *AccessEnforcer) CheckModelAccess(ctx context.Context, accountID, model, provider string) bool {
	rules, err := e.rulesFor(ctx, accountID)
	if err != nil {
		return false
	}
	if len(rules.models) > 0 && !MatchPattern(rules.models, model) {
		return false
	}
	if provider != "" && len(rules.providers) > 0 && !MatchPattern(rules.providers, provider) {
		return false
	}
	return true
}

// MatchPattern reports whether value matches an allow-list entry; a trailing '*'
// acts as a prefix wildcard.
func MatchPattern(list []string, value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, entry := range list {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if entry == "" {
			continue
		}
		if strings.HasSuffix(entry, "*") {
			if strings.HasPrefix(value, strings.TrimSuffix(entry, "*")) {
				return true
			}
			continue
		}
		if entry == value {
			return true
		}
	}
	return false
}
