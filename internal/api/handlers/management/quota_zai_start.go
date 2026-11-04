package management

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// Start Plan authenticates with the ZCode JWT, never a Coding Plan API key.
// Reference: zai-org/ZCode docs/zai-start-plan-provider.md, version 3.16.3.
const zaiStartVersion = "3.16.3"

type zaiStartCredential struct {
	Token  string `json:"token"`
	Device string `json:"device_mid"`
}

func (h *Handler) zaiStartPath(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(filepath.Dir(h.configFilePath), ".zai-start-plan", hex.EncodeToString(sum[:])+".json")
}

func (h *Handler) saveZAIStartCredential(key, token string) error {
	if strings.TrimSpace(token) == "" {
		return errors.New("Z.ai login returned no Start Plan session token")
	}
	device, err := uuid.NewRandom()
	if err != nil {
		return err
	}
	credential := zaiStartCredential{Token: token, Device: device.String()}
	if old, err := h.loadZAIStartCredential(key); err == nil {
		credential.Device = old.Device
	}
	return h.writeZAIStartCredential(key, credential)
}

func (h *Handler) writeZAIStartCredential(key string, credential zaiStartCredential) error {
	path := h.zaiStartPath(key)
	data, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".credential-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (h *Handler) loadZAIStartCredential(key string) (zaiStartCredential, error) {
	var credential zaiStartCredential
	data, err := os.ReadFile(h.zaiStartPath(key))
	if err == nil {
		err = json.Unmarshal(data, &credential)
	}
	if err != nil || credential.Token == "" || credential.Device == "" {
		return credential, errors.New("sign in to Z.ai again to enable Start Plan quota")
	}
	// Migrate the former 32-byte hex identity deterministically, including concurrent reads.
	if len(credential.Device) == 64 {
		if raw, decodeErr := hex.DecodeString(credential.Device); decodeErr == nil {
			var device uuid.UUID
			device = uuid.UUID(raw[:16])
			device[6] = (device[6] & 0x0f) | 0x40
			device[8] = (device[8] & 0x3f) | 0x80
			credential.Device = device.String()
			if err = h.writeZAIStartCredential(key, credential); err != nil {
				return credential, errors.New("failed to migrate Z.ai Start Plan device identity")
			}
		}
	}
	if _, err = uuid.Parse(credential.Device); err != nil {
		return credential, errors.New("invalid Z.ai Start Plan device identity; sign in again")
	}

	return credential, nil
}

type zaiStartEntitlement struct {
	ID     string `json:"entitlement_id"`
	Period string `json:"period"`
}
type zaiStartPlan struct {
	Entitlements []zaiStartEntitlement `json:"entitlements"`
	UserPlanID   string                `json:"user_plan_id"`
	PlanID       string                `json:"plan_id"`
	Name         string                `json:"name"`
	Status       string                `json:"status"`
	StartsAt     json.RawMessage       `json:"starts_at"`
	EndsAt       json.RawMessage       `json:"ends_at"`
}
type zaiStartBalance struct {
	EntitlementID string          `json:"entitlement_id"`
	Capabilities  []string        `json:"capabilities"`
	BucketID      string          `json:"bucket_id"`
	UserPlanID    string          `json:"user_plan_id"`
	PlanID        string          `json:"plan_id"`
	ShowName      string          `json:"show_name"`
	Meter         string          `json:"meter"`
	UnitType      string          `json:"unit_type"`
	Total         json.RawMessage `json:"total_units"`
	Used          json.RawMessage `json:"used_units"`
	Reserved      json.RawMessage `json:"reserved_units"`
	Remaining     json.RawMessage `json:"remaining_units"`
	Available     json.RawMessage `json:"available_units"`
	PeriodStart   json.RawMessage `json:"period_start"`
	PeriodEnd     json.RawMessage `json:"period_end"`
	ExpiresAt     json.RawMessage `json:"expires_at"`
}
type zaiStartData struct {
	ServerTime json.RawMessage   `json:"server_time"`
	Plans      []zaiStartPlan    `json:"plans"`
	Balances   []zaiStartBalance `json:"balances"`
}

func (z zaiClient) startQuota(ctx context.Context, credential zaiStartCredential) (zaiStartData, error) {
	var data zaiStartData
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, z.zcode+"/api/v1/zcode-plan/billing/balance?app_version="+zaiStartVersion, nil)
	if err != nil {
		return data, errors.New("invalid Z.ai Start Plan endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+credential.Token)
	req.Header.Set("X-Device-Mid", credential.Device)
	req.Header.Set("Accept", "application/json")
	resp, err := z.client.Do(req)
	if err != nil {
		return data, errors.New("Z.ai Start Plan connection failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return data, errors.New("Z.ai Start Plan session expired; sign in to Z.ai again")
	}
	if resp.StatusCode != http.StatusOK {
		return data, fmt.Errorf("Z.ai Start Plan quota request failed (HTTP %d)", resp.StatusCode)
	}
	var envelope struct {
		Code    json.RawMessage `json:"code"`
		Success *bool           `json:"success"`
		Data    *zaiStartData   `json:"data"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&envelope); err != nil {
		return data, errors.New("invalid Z.ai Start Plan response")
	}
	code := strings.Trim(string(envelope.Code), "\"")
	if (code != "" && code != "null" && code != "0" && code != "200") || (envelope.Success != nil && !*envelope.Success) {
		return data, errors.New("Z.ai rejected Start Plan quota request; sign in again if the session has expired")
	}
	if envelope.Data == nil || envelope.Data.Plans == nil || envelope.Data.Balances == nil {
		return data, errors.New("incomplete Z.ai Start Plan balance response")
	}
	return *envelope.Data, nil
}
