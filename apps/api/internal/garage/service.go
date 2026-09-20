// Package garage owns vehicles and their odometer history.
package garage

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Service struct {
	store   *db.Store
	decoder *VINDecoder
	billing config.Billing
}

func NewService(store *db.Store, decoder *VINDecoder, billing config.Billing) *Service {
	return &Service{store: store, decoder: decoder, billing: billing}
}

// Vehicle is the API view.
//
// Every distance is in metres and every amount in minor currency units: the API
// speaks canonical units only, and the clients convert for display (§03). That
// keeps one rounding rule in the system instead of one per endpoint.
type Vehicle struct {
	ID                 uuid.UUID   `json:"id"`
	Nickname           string      `json:"nickname"`
	VIN                *string     `json:"vin"`
	PlatformKey        string      `json:"platform_key"`
	Make               string      `json:"make"`
	Model              string      `json:"model"`
	ModelYear          *int32      `json:"model_year"`
	Trim               string      `json:"trim"`
	Engine             string      `json:"engine"`
	BodyStyle          string      `json:"body_style"`
	Plate              string      `json:"plate"`
	TireSize           string      `json:"tire_size"`
	PurchaseDate       *httpx.Date `json:"purchase_date"`
	PurchasePriceCents *int64      `json:"purchase_price_cents"`
	Currency           string      `json:"currency"`
	OdometerMeters     int64       `json:"odometer_meters"` // derived
	DutyCycle          string      `json:"duty_cycle"`
	Status             string      `json:"status"`
	Notes              string      `json:"notes"`
	PhotoAttachmentID  *uuid.UUID  `json:"photo_attachment_id"`
	CreatedAt          time.Time   `json:"created_at"`
	UpdatedAt          time.Time   `json:"updated_at"`
}

func toVehicle(row sqlcgen.Vehicle) Vehicle {
	return Vehicle{
		ID:                 row.ID,
		Nickname:           row.Nickname,
		VIN:                row.Vin,
		PlatformKey:        row.PlatformKey,
		Make:               row.Make,
		Model:              row.Model,
		ModelYear:          row.ModelYear,
		Trim:               row.Trim,
		Engine:             row.Engine,
		BodyStyle:          row.BodyStyle,
		Plate:              row.Plate,
		TireSize:           row.TireSize,
		PurchaseDate:       httpx.NullableDate(row.PurchaseDate),
		PurchasePriceCents: row.PurchasePriceCents,
		Currency:           row.Currency,
		OdometerMeters:     row.OdometerMeters,
		DutyCycle:          row.DutyCycle,
		Status:             row.Status,
		Notes:              row.Notes,
		PhotoAttachmentID:  row.PhotoAttachmentID,
		CreatedAt:          row.CreatedAt,
		UpdatedAt:          row.UpdatedAt,
	}
}

// OdometerReading is the API view of a single mileage observation.
type OdometerReading struct {
	ID              uuid.UUID  `json:"id"`
	VehicleID       uuid.UUID  `json:"vehicle_id"`
	RecordedOn      httpx.Date `json:"recorded_on"`
	OdometerMeters  int64      `json:"odometer_meters"`
	Source          string     `json:"source"`
	ServiceRecordID *uuid.UUID `json:"service_record_id"`
	Note            string     `json:"note"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func toReading(row sqlcgen.OdometerReading) OdometerReading {
	return OdometerReading{
		ID:              row.ID,
		VehicleID:       row.VehicleID,
		RecordedOn:      httpx.DateOf(row.RecordedOn),
		OdometerMeters:  row.OdometerMeters,
		Source:          row.Source,
		ServiceRecordID: row.ServiceRecordID,
		Note:            row.Note,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

// --- input ---

// VehicleInput is the create/replace body. Note the absence of odometer_meters:
// the current reading is derived, so a starting mileage is supplied as
// InitialOdometerMeters, which creates a first odometer reading instead.
type VehicleInput struct {
	ID                    *uuid.UUID  `json:"id"`
	Nickname              string      `json:"nickname"`
	VIN                   *string     `json:"vin"`
	PlatformKey           string      `json:"platform_key"`
	Make                  string      `json:"make"`
	Model                 string      `json:"model"`
	ModelYear             *int32      `json:"model_year"`
	Trim                  string      `json:"trim"`
	Engine                string      `json:"engine"`
	BodyStyle             string      `json:"body_style"`
	Plate                 string      `json:"plate"`
	TireSize              string      `json:"tire_size"`
	PurchaseDate          *httpx.Date `json:"purchase_date"`
	PurchasePriceCents    *int64      `json:"purchase_price_cents"`
	Currency              string      `json:"currency"`
	DutyCycle             string      `json:"duty_cycle"`
	Status                string      `json:"status"`
	Notes                 string      `json:"notes"`
	InitialOdometerMeters *int64      `json:"initial_odometer_meters"`
}

// VehiclePatch carries only the fields the client sent; a nil pointer means
// "leave alone", which is what makes PATCH safe to issue from two tabs at once.
type VehiclePatch struct {
	Nickname           *string     `json:"nickname"`
	VIN                *string     `json:"vin"`
	PlatformKey        *string     `json:"platform_key"`
	Make               *string     `json:"make"`
	Model              *string     `json:"model"`
	ModelYear          *int32      `json:"model_year"`
	Trim               *string     `json:"trim"`
	Engine             *string     `json:"engine"`
	BodyStyle          *string     `json:"body_style"`
	Plate              *string     `json:"plate"`
	TireSize           *string     `json:"tire_size"`
	PurchaseDate       *httpx.Date `json:"purchase_date"`
	PurchasePriceCents *int64      `json:"purchase_price_cents"`
	Currency           *string     `json:"currency"`
	DutyCycle          *string     `json:"duty_cycle"`
	Status             *string     `json:"status"`
	Notes              *string     `json:"notes"`
}

// --- reads ---

func (s *Service) List(ctx context.Context, accountID uuid.UUID) ([]Vehicle, error) {
	rows, err := s.store.ListVehicles(ctx, accountID)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list vehicles: %w", err))
	}
	out := make([]Vehicle, 0, len(rows))
	for _, row := range rows {
		out = append(out, toVehicle(row))
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, accountID, vehicleID uuid.UUID) (*Vehicle, error) {
	row, err := s.store.GetVehicle(ctx, sqlcgen.GetVehicleParams{ID: vehicleID, AccountID: accountID})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("vehicle")
		}
		return nil, httpx.Internal(fmt.Errorf("get vehicle: %w", err))
	}
	vehicle := toVehicle(row)
	return &vehicle, nil
}

// --- writes ---

func (s *Service) Create(ctx context.Context, accountID uuid.UUID, in VehicleInput) (*Vehicle, error) {
	normalized, err := s.normalizeInput(in)
	if err != nil {
		return nil, err
	}

	if err := s.enforceVehicleLimit(ctx, accountID); err != nil {
		return nil, err
	}

	// The client supplies the id so a retried create converges on one row rather
	// than producing duplicates (§09).
	id := uuid.New()
	if in.ID != nil {
		id = *in.ID
	}

	var created sqlcgen.Vehicle
	err = s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		row, err := q.UpsertVehicle(ctx, sqlcgen.UpsertVehicleParams{
			ID:                 id,
			AccountID:          accountID,
			Nickname:           normalized.Nickname,
			Vin:                normalized.VIN,
			PlatformKey:        normalized.PlatformKey,
			Make:               normalized.Make,
			Model:              normalized.Model,
			ModelYear:          normalized.ModelYear,
			Trim:               normalized.Trim,
			Engine:             normalized.Engine,
			BodyStyle:          normalized.BodyStyle,
			Plate:              normalized.Plate,
			TireSize:           normalized.TireSize,
			PurchaseDate:       normalized.PurchaseDate.TimePtr(),
			PurchasePriceCents: normalized.PurchasePriceCents,
			Currency:           normalized.Currency,
			DutyCycle:          normalized.DutyCycle,
			Status:             normalized.Status,
			Notes:              normalized.Notes,
		})
		if err != nil {
			return fmt.Errorf("upsert vehicle: %w", err)
		}

		if in.InitialOdometerMeters != nil && *in.InitialOdometerMeters > 0 {
			if _, err := q.UpsertOdometerReading(ctx, sqlcgen.UpsertOdometerReadingParams{
				ID:             uuid.New(),
				AccountID:      accountID,
				VehicleID:      row.ID,
				RecordedOn:     time.Now().UTC().Truncate(24 * time.Hour),
				OdometerMeters: *in.InitialOdometerMeters,
				Source:         "manual",
				Note:           "Starting odometer",
			}); err != nil {
				return fmt.Errorf("create initial odometer reading: %w", err)
			}
			row, err = q.RecomputeVehicleOdometer(ctx, row.ID)
			if err != nil {
				return fmt.Errorf("recompute odometer: %w", err)
			}
		}

		created = row
		return nil
	})
	if err != nil {
		return nil, httpx.Internal(err)
	}
	if created.ID == uuid.Nil {
		// UpsertVehicle returned no row, meaning the id already belongs to a
		// different account.
		return nil, httpx.Conflict("id_taken", "That vehicle id is already in use.")
	}

	vehicle := toVehicle(created)
	return &vehicle, nil
}

func (s *Service) Update(ctx context.Context, accountID, vehicleID uuid.UUID, patch VehiclePatch) (*Vehicle, error) {
	fields := map[string]string{}

	if patch.Nickname != nil {
		trimmed := strings.TrimSpace(*patch.Nickname)
		if trimmed == "" {
			fields["nickname"] = "Required."
		} else if utf8.RuneCountInString(trimmed) > 120 {
			fields["nickname"] = "Must be 120 characters or fewer."
		}
		patch.Nickname = &trimmed
	}

	// An explicitly null VIN clears the column; an absent one leaves it. The
	// generated UPDATE cannot tell those apart from a single nullable parameter,
	// hence the separate clear flag.
	clearVIN := false
	if patch.VIN != nil {
		normalized := NormalizeVIN(*patch.VIN)
		if normalized == "" {
			clearVIN = true
			patch.VIN = nil
		} else if err := ValidateVIN(normalized); err != nil {
			fields["vin"] = capitalize(err.Error())
		} else {
			patch.VIN = &normalized
		}
	}

	if patch.DutyCycle != nil && !validDutyCycle(*patch.DutyCycle) {
		fields["duty_cycle"] = "Must be normal or severe."
	}
	if patch.Status != nil && !validStatus(*patch.Status) {
		fields["status"] = "Must be active, sold or archived."
	}
	if patch.Currency != nil {
		code := strings.ToUpper(strings.TrimSpace(*patch.Currency))
		if len(code) != 3 {
			fields["currency"] = "Must be a three-letter currency code."
		}
		patch.Currency = &code
	}
	if patch.ModelYear != nil && (*patch.ModelYear < 1885 || *patch.ModelYear > 2100) {
		fields["model_year"] = "Must be between 1885 and 2100."
	}
	if patch.PurchasePriceCents != nil && *patch.PurchasePriceCents < 0 {
		fields["purchase_price_cents"] = "Must not be negative."
	}
	if len(fields) > 0 {
		return nil, httpx.Invalid(fields)
	}

	row, err := s.store.UpdateVehicle(ctx, sqlcgen.UpdateVehicleParams{
		ID:                 vehicleID,
		AccountID:          accountID,
		Nickname:           patch.Nickname,
		ClearVin:           clearVIN,
		Vin:                patch.VIN,
		PlatformKey:        patch.PlatformKey,
		Make:               patch.Make,
		Model:              patch.Model,
		ModelYear:          patch.ModelYear,
		Trim:               patch.Trim,
		Engine:             patch.Engine,
		BodyStyle:          patch.BodyStyle,
		Plate:              patch.Plate,
		TireSize:           patch.TireSize,
		PurchaseDate:       patch.PurchaseDate.TimePtr(),
		PurchasePriceCents: patch.PurchasePriceCents,
		Currency:           patch.Currency,
		DutyCycle:          patch.DutyCycle,
		Status:             patch.Status,
		Notes:              patch.Notes,
	})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("vehicle")
		}
		return nil, httpx.Internal(fmt.Errorf("update vehicle: %w", err))
	}

	vehicle := toVehicle(row)
	return &vehicle, nil
}

func (s *Service) Delete(ctx context.Context, accountID, vehicleID uuid.UUID) error {
	// Soft delete: the tombstone is what tells a synced client the row is gone
	// (§09). Cascading hard deletes would leave other devices showing a vehicle
	// that no longer exists.
	if _, err := s.store.SoftDeleteVehicle(ctx, sqlcgen.SoftDeleteVehicleParams{
		ID: vehicleID, AccountID: accountID,
	}); err != nil {
		if db.IsNotFound(err) {
			return httpx.NotFound("vehicle")
		}
		return httpx.Internal(fmt.Errorf("delete vehicle: %w", err))
	}
	return nil
}

// --- odometer ---

type OdometerInput struct {
	ID             *uuid.UUID  `json:"id"`
	RecordedOn     *httpx.Date `json:"recorded_on"`
	OdometerMeters int64       `json:"odometer_meters"`
	Note           string      `json:"note"`
}

func (s *Service) ListReadings(ctx context.Context, accountID, vehicleID uuid.UUID) ([]OdometerReading, error) {
	if _, err := s.Get(ctx, accountID, vehicleID); err != nil {
		return nil, err
	}
	rows, err := s.store.ListOdometerReadings(ctx, sqlcgen.ListOdometerReadingsParams{
		VehicleID: vehicleID, AccountID: accountID,
	})
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list odometer readings: %w", err))
	}
	out := make([]OdometerReading, 0, len(rows))
	for _, row := range rows {
		out = append(out, toReading(row))
	}
	return out, nil
}

func (s *Service) AddReading(ctx context.Context, accountID, vehicleID uuid.UUID, in OdometerInput) (*OdometerReading, error) {
	if _, err := s.Get(ctx, accountID, vehicleID); err != nil {
		return nil, err
	}
	if in.OdometerMeters < 0 {
		return nil, httpx.Invalid(map[string]string{"odometer_meters": "Must not be negative."})
	}

	recordedOn := time.Now().UTC().Truncate(24 * time.Hour)
	if in.RecordedOn != nil && !in.RecordedOn.IsZero() {
		recordedOn = in.RecordedOn.Time
	}
	if recordedOn.After(time.Now().UTC().AddDate(0, 0, 1)) {
		return nil, httpx.Invalid(map[string]string{"recorded_on": "Cannot be in the future."})
	}

	id := uuid.New()
	if in.ID != nil {
		id = *in.ID
	}

	var reading sqlcgen.OdometerReading
	err := s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		row, err := q.UpsertOdometerReading(ctx, sqlcgen.UpsertOdometerReadingParams{
			ID:             id,
			AccountID:      accountID,
			VehicleID:      vehicleID,
			RecordedOn:     recordedOn,
			OdometerMeters: in.OdometerMeters,
			Source:         "manual",
			Note:           strings.TrimSpace(in.Note),
		})
		if err != nil {
			return fmt.Errorf("upsert odometer reading: %w", err)
		}
		if _, err := q.RecomputeVehicleOdometer(ctx, vehicleID); err != nil {
			return fmt.Errorf("recompute odometer: %w", err)
		}
		reading = row
		return nil
	})
	if err != nil {
		return nil, httpx.Internal(err)
	}

	out := toReading(reading)
	return &out, nil
}

func (s *Service) DeleteReading(ctx context.Context, accountID, readingID uuid.UUID) error {
	return s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		row, err := q.SoftDeleteOdometerReading(ctx, sqlcgen.SoftDeleteOdometerReadingParams{
			ID: readingID, AccountID: accountID,
		})
		if err != nil {
			if db.IsNotFound(err) {
				return httpx.NotFound("odometer reading")
			}
			return httpx.Internal(fmt.Errorf("delete odometer reading: %w", err))
		}
		if _, err := q.RecomputeVehicleOdometer(ctx, row.VehicleID); err != nil {
			return httpx.Internal(fmt.Errorf("recompute odometer: %w", err))
		}
		return nil
	})
}

// --- VIN decode ---

// DecodeVIN resolves a VIN without touching a vehicle, which is what the "add
// vehicle" form calls to prefill itself.
func (s *Service) DecodeVIN(ctx context.Context, vin string) (*VINDecodeResult, error) {
	normalized := NormalizeVIN(vin)
	if err := ValidateVIN(normalized); err != nil {
		return nil, httpx.Invalid(map[string]string{"vin": capitalize(err.Error())})
	}
	result, err := s.decoder.Decode(ctx, normalized)
	if err != nil {
		// vPIC being slow or down must never block adding a vehicle.
		slog.WarnContext(ctx, "vin decode failed", "error", err)
		return nil, &httpx.Error{
			Status:  http.StatusBadGateway,
			Code:    "vin_decode_unavailable",
			Message: "The NHTSA VIN service did not respond. You can still enter the details by hand.",
		}
	}
	return result, nil
}

// CacheVINDecode stores the raw vPIC payload on the vehicle so the lookup is
// made at most once per vehicle.
func (s *Service) CacheVINDecode(ctx context.Context, accountID, vehicleID uuid.UUID, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	if err := s.store.SetVehicleVinDecoded(ctx, sqlcgen.SetVehicleVinDecodedParams{
		ID: vehicleID, AccountID: accountID, VinDecoded: raw,
	}); err != nil {
		slog.WarnContext(ctx, "could not cache vin decode", "error", err, "vehicle_id", vehicleID)
	}
}

// --- helpers ---

// enforceVehicleLimit applies the free-tier cap (§12).
//
// The tier is read from the entitlements table on every call, never from the
// access-token claim. Gating on the claim meant an account that had just paid
// kept being told to pay for the rest of the token's 15-minute life — and on
// the Stripe webhook path that is unavoidable, because the grant happens
// server-to-server with no session to re-issue. Correctness is worth one
// primary-key lookup on an action that happens a handful of times per account.
//
// Checked on create only: an account that downgrades keeps read access to
// everything it already entered, because taking a user's own maintenance
// history away would be indefensible.
func (s *Service) enforceVehicleLimit(ctx context.Context, accountID uuid.UUID) error {
	entitlement, err := s.store.EnsureEntitlement(ctx, accountID)
	if err != nil {
		return httpx.Internal(fmt.Errorf("load entitlement: %w", err))
	}
	if entitlement.Tier != "free" {
		return nil
	}
	count, err := s.store.CountVehicles(ctx, accountID)
	if err != nil {
		return httpx.Internal(fmt.Errorf("count vehicles: %w", err))
	}
	if count >= int64(s.billing.FreeTierVehicles) {
		return &httpx.Error{
			Status: http.StatusPaymentRequired,
			Code:   "free_tier_limit",
			Message: fmt.Sprintf(
				"The free tier covers %d vehicles. Unlock the full garage to add more.",
				s.billing.FreeTierVehicles),
		}
	}
	return nil
}

func (s *Service) normalizeInput(in VehicleInput) (VehicleInput, error) {
	fields := map[string]string{}

	in.Nickname = strings.TrimSpace(in.Nickname)
	switch {
	case in.Nickname == "":
		fields["nickname"] = "Required."
	case utf8.RuneCountInString(in.Nickname) > 120:
		fields["nickname"] = "Must be 120 characters or fewer."
	}

	if in.VIN != nil {
		normalized := NormalizeVIN(*in.VIN)
		if normalized == "" {
			in.VIN = nil
		} else if err := ValidateVIN(normalized); err != nil {
			fields["vin"] = capitalize(err.Error())
		} else {
			in.VIN = &normalized
		}
	}

	if in.Currency == "" {
		in.Currency = "USD"
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if len(in.Currency) != 3 {
		fields["currency"] = "Must be a three-letter currency code."
	}

	if in.DutyCycle == "" {
		in.DutyCycle = "normal"
	}
	if !validDutyCycle(in.DutyCycle) {
		fields["duty_cycle"] = "Must be normal or severe."
	}

	if in.Status == "" {
		in.Status = "active"
	}
	if !validStatus(in.Status) {
		fields["status"] = "Must be active, sold or archived."
	}

	if in.ModelYear != nil && (*in.ModelYear < 1885 || *in.ModelYear > 2100) {
		fields["model_year"] = "Must be between 1885 and 2100."
	}
	if in.PurchasePriceCents != nil && *in.PurchasePriceCents < 0 {
		fields["purchase_price_cents"] = "Must not be negative."
	}
	if in.InitialOdometerMeters != nil && *in.InitialOdometerMeters < 0 {
		fields["initial_odometer_meters"] = "Must not be negative."
	}

	// A VIN-less build still needs a platform key so a Phase 2 pack can bind to
	// it; fall back to a slug of whatever identifying text we have.
	in.PlatformKey = Slugify(in.PlatformKey)
	if in.PlatformKey == "" {
		in.PlatformKey = SuggestPlatformKey(in.Make, in.Model, in.ModelYear)
	}
	if in.PlatformKey == "" {
		in.PlatformKey = Slugify(in.Nickname)
	}

	in.Make = strings.TrimSpace(in.Make)
	in.Model = strings.TrimSpace(in.Model)
	in.Trim = strings.TrimSpace(in.Trim)
	in.Engine = strings.TrimSpace(in.Engine)
	in.BodyStyle = strings.TrimSpace(in.BodyStyle)
	in.Plate = strings.TrimSpace(in.Plate)
	in.TireSize = strings.TrimSpace(in.TireSize)
	in.Notes = strings.TrimSpace(in.Notes)

	if len(fields) > 0 {
		return in, httpx.Invalid(fields)
	}
	return in, nil
}

func validDutyCycle(v string) bool { return v == "normal" || v == "severe" }

func validStatus(v string) bool {
	switch v {
	case "active", "sold", "archived":
		return true
	}
	return false
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
