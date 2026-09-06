// Package records owns the maintenance items tracked against a vehicle and the
// service records that satisfy them.
package records

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/units"
)

type Service struct{ store *db.Store }

func NewService(store *db.Store) *Service { return &Service{store: store} }

// --- views ---

// ServiceDef is a row from the canonical first-party catalogue (§07).
type ServiceDef struct {
	ID                  uuid.UUID `json:"id"`
	Key                 string    `json:"key"`
	Name                string    `json:"name"`
	Category            string    `json:"category"`
	HintIntervalMonths  *int32    `json:"hint_interval_months"`
	HintIntervalMeters  *int64    `json:"hint_interval_meters"`
	SevereDutySensitive bool      `json:"severe_duty_sensitive"`
}

func toServiceDef(row sqlcgen.ServiceDef) ServiceDef {
	return ServiceDef{
		ID:                  row.ID,
		Key:                 row.Key,
		Name:                row.Name,
		Category:            row.Category,
		HintIntervalMonths:  row.HintIntervalMonths,
		HintIntervalMeters:  row.HintIntervalMeters,
		SevereDutySensitive: row.SevereDutySensitive,
	}
}

type MaintItem struct {
	ID             uuid.UUID   `json:"id"`
	VehicleID      uuid.UUID   `json:"vehicle_id"`
	ServiceDefID   uuid.UUID   `json:"service_def_id"`
	Name           string      `json:"name"`
	IntervalMonths *int32      `json:"interval_months"`
	IntervalMeters *int64      `json:"interval_meters"`
	SevereOnly     bool        `json:"severe_only"`
	Source         string      `json:"source"`
	LastDoneOn     *httpx.Date `json:"last_done_on"`     // derived
	LastDoneMeters *int64      `json:"last_done_meters"` // derived
	Notes          string      `json:"notes"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

func toMaintItem(row sqlcgen.MaintItem) MaintItem {
	return MaintItem{
		ID:             row.ID,
		VehicleID:      row.VehicleID,
		ServiceDefID:   row.ServiceDefID,
		Name:           row.Name,
		IntervalMonths: row.IntervalMonths,
		IntervalMeters: row.IntervalMeters,
		SevereOnly:     row.SevereOnly,
		Source:         row.Source,
		LastDoneOn:     httpx.NullableDate(row.LastDoneOn),
		LastDoneMeters: row.LastDoneMeters,
		Notes:          row.Notes,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

type PartLine struct {
	ID             uuid.UUID `json:"id"`
	Description    string    `json:"description"`
	PartNumber     string    `json:"part_number"`
	QuantityMilli  int64     `json:"quantity_milli"`
	UnitCostCents  int64     `json:"unit_cost_cents"`
	TotalCostCents int64     `json:"total_cost_cents"`
	Currency       string    `json:"currency"`
	Position       int32     `json:"position"`
}

func toPartLine(row sqlcgen.PartLine) PartLine {
	return PartLine{
		ID:             row.ID,
		Description:    row.Description,
		PartNumber:     row.PartNumber,
		QuantityMilli:  row.QuantityMilli,
		UnitCostCents:  row.UnitCostCents,
		TotalCostCents: units.LineTotalCents(row.UnitCostCents, row.QuantityMilli),
		Currency:       row.Currency,
		Position:       row.Position,
	}
}

type ServiceRecord struct {
	ID             uuid.UUID   `json:"id"`
	VehicleID      uuid.UUID   `json:"vehicle_id"`
	PerformedOn    httpx.Date  `json:"performed_on"`
	OdometerMeters *int64      `json:"odometer_meters"`
	PerformedBy    string      `json:"performed_by"`
	Vendor         string      `json:"vendor"`
	LaborCostCents int64       `json:"labor_cost_cents"`
	TotalCostCents int64       `json:"total_cost_cents"` // derived
	Currency       string      `json:"currency"`
	Notes          string      `json:"notes"`
	State          string      `json:"state"`
	ConfirmedAt    *time.Time  `json:"confirmed_at"`
	MaintItemIDs   []uuid.UUID `json:"maint_item_ids"`
	PartLines      []PartLine  `json:"part_lines"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

func toServiceRecord(row sqlcgen.ServiceRecord, itemIDs []uuid.UUID, lines []PartLine) ServiceRecord {
	if itemIDs == nil {
		itemIDs = []uuid.UUID{}
	}
	if lines == nil {
		lines = []PartLine{}
	}
	return ServiceRecord{
		ID:             row.ID,
		VehicleID:      row.VehicleID,
		PerformedOn:    httpx.DateOf(row.PerformedOn),
		OdometerMeters: row.OdometerMeters,
		PerformedBy:    row.PerformedBy,
		Vendor:         row.Vendor,
		LaborCostCents: row.LaborCostCents,
		TotalCostCents: row.TotalCostCents,
		Currency:       row.Currency,
		Notes:          row.Notes,
		State:          row.State,
		ConfirmedAt:    row.ConfirmedAt,
		MaintItemIDs:   itemIDs,
		PartLines:      lines,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

// --- catalogue ---

func (s *Service) ListServiceDefs(ctx context.Context) ([]ServiceDef, error) {
	rows, err := s.store.ListServiceDefs(ctx)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list service defs: %w", err))
	}
	out := make([]ServiceDef, 0, len(rows))
	for _, row := range rows {
		out = append(out, toServiceDef(row))
	}
	return out, nil
}

// --- maintenance items ---

type MaintItemInput struct {
	ID             *uuid.UUID `json:"id"`
	ServiceDefID   uuid.UUID  `json:"service_def_id"`
	Name           string     `json:"name"`
	IntervalMonths *int32     `json:"interval_months"`
	IntervalMeters *int64     `json:"interval_meters"`
	SevereOnly     bool       `json:"severe_only"`
	Notes          string     `json:"notes"`
}

type MaintItemPatch struct {
	Name           *string `json:"name"`
	IntervalMonths *int32  `json:"interval_months"`
	IntervalMeters *int64  `json:"interval_meters"`
	SevereOnly     *bool   `json:"severe_only"`
	Notes          *string `json:"notes"`

	// JSON cannot distinguish an absent field from an explicit null once decoded
	// into a pointer, and for a dual interval that difference matters: dropping
	// the distance half is a real edit. These flags make the intent explicit
	// rather than guessing from a nil.
	ClearIntervalMonths bool `json:"clear_interval_months"`
	ClearIntervalMeters bool `json:"clear_interval_meters"`
}

func (s *Service) ListMaintItems(ctx context.Context, accountID, vehicleID uuid.UUID) ([]MaintItem, error) {
	rows, err := s.store.ListMaintItems(ctx, sqlcgen.ListMaintItemsParams{
		VehicleID: vehicleID, AccountID: accountID,
	})
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list maintenance items: %w", err))
	}
	out := make([]MaintItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, toMaintItem(row))
	}
	return out, nil
}

func (s *Service) CreateMaintItem(ctx context.Context, accountID, vehicleID uuid.UUID, in MaintItemInput) (*MaintItem, error) {
	fields := map[string]string{}

	if in.ServiceDefID == uuid.Nil {
		fields["service_def_id"] = "Required."
	}
	// The schema enforces this too, but a CHECK violation surfaces as a 500
	// rather than telling the user which field to fix.
	if in.IntervalMonths == nil && in.IntervalMeters == nil {
		fields["interval"] = "Set a time interval, a distance interval, or both."
	}
	if in.IntervalMonths != nil && *in.IntervalMonths <= 0 {
		fields["interval_months"] = "Must be greater than zero."
	}
	if in.IntervalMeters != nil && *in.IntervalMeters <= 0 {
		fields["interval_meters"] = "Must be greater than zero."
	}
	in.Name = strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(in.Name) > 120 {
		fields["name"] = "Must be 120 characters or fewer."
	}
	if len(fields) > 0 {
		return nil, httpx.Invalid(fields)
	}

	if _, err := s.store.GetServiceDef(ctx, in.ServiceDefID); err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.Invalid(map[string]string{"service_def_id": "Not a known service type."})
		}
		return nil, httpx.Internal(fmt.Errorf("lookup service def: %w", err))
	}

	id := uuid.New()
	if in.ID != nil {
		id = *in.ID
	}

	row, err := s.store.UpsertMaintItem(ctx, sqlcgen.UpsertMaintItemParams{
		ID:             id,
		AccountID:      accountID,
		VehicleID:      vehicleID,
		ServiceDefID:   in.ServiceDefID,
		Name:           in.Name,
		IntervalMonths: in.IntervalMonths,
		IntervalMeters: in.IntervalMeters,
		SevereOnly:     in.SevereOnly,
		Source:         "custom", // Phase 2 sets 'pack' when applied from a schedule pack.
		Notes:          strings.TrimSpace(in.Notes),
	})
	if err != nil {
		if db.IsUniqueViolation(err, "maint_items_vehicle_service_def_uniq") {
			return nil, httpx.Conflict("duplicate_item",
				"This vehicle already tracks that service. Give it a different name to track a second one.")
		}
		return nil, httpx.Internal(fmt.Errorf("create maintenance item: %w", err))
	}

	item := toMaintItem(row)
	return &item, nil
}

func (s *Service) UpdateMaintItem(ctx context.Context, accountID, itemID uuid.UUID, patch MaintItemPatch) (*MaintItem, error) {
	existing, err := s.store.GetMaintItem(ctx, sqlcgen.GetMaintItemParams{ID: itemID, AccountID: accountID})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("maintenance item")
		}
		return nil, httpx.Internal(fmt.Errorf("get maintenance item: %w", err))
	}

	fields := map[string]string{}

	if patch.IntervalMonths != nil && *patch.IntervalMonths <= 0 {
		fields["interval_months"] = "Must be greater than zero."
	}
	if patch.IntervalMeters != nil && *patch.IntervalMeters <= 0 {
		fields["interval_meters"] = "Must be greater than zero."
	}

	// Guard the schema's "at least one interval" rule with a message that names
	// the problem instead of letting the CHECK constraint surface as a 500.
	resultingMonths := existing.IntervalMonths
	switch {
	case patch.ClearIntervalMonths:
		resultingMonths = nil
	case patch.IntervalMonths != nil:
		resultingMonths = patch.IntervalMonths
	}
	resultingMeters := existing.IntervalMeters
	switch {
	case patch.ClearIntervalMeters:
		resultingMeters = nil
	case patch.IntervalMeters != nil:
		resultingMeters = patch.IntervalMeters
	}
	if resultingMonths == nil && resultingMeters == nil {
		fields["interval"] = "Keep at least one of the time or distance intervals."
	}

	if patch.Name != nil {
		trimmed := strings.TrimSpace(*patch.Name)
		if utf8.RuneCountInString(trimmed) > 120 {
			fields["name"] = "Must be 120 characters or fewer."
		}
		patch.Name = &trimmed
	}
	if len(fields) > 0 {
		return nil, httpx.Invalid(fields)
	}

	// Editing a pack-derived interval makes it an override, so Phase 2 can still
	// show what the pack said and offer to revert (§06).
	var source *string
	if existing.Source == "pack" && (patch.IntervalMonths != nil || patch.IntervalMeters != nil) {
		override := "pack_override"
		source = &override
	}

	row, err := s.store.UpdateMaintItem(ctx, sqlcgen.UpdateMaintItemParams{
		ID:                  itemID,
		AccountID:           accountID,
		Name:                patch.Name,
		ClearIntervalMonths: patch.ClearIntervalMonths,
		IntervalMonths:      patch.IntervalMonths,
		ClearIntervalMeters: patch.ClearIntervalMeters,
		IntervalMeters:      patch.IntervalMeters,
		SevereOnly:          patch.SevereOnly,
		Source:              source,
		Notes:               patch.Notes,
	})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("maintenance item")
		}
		return nil, httpx.Internal(fmt.Errorf("update maintenance item: %w", err))
	}

	item := toMaintItem(row)
	return &item, nil
}

func (s *Service) DeleteMaintItem(ctx context.Context, accountID, itemID uuid.UUID) error {
	if _, err := s.store.SoftDeleteMaintItem(ctx, sqlcgen.SoftDeleteMaintItemParams{
		ID: itemID, AccountID: accountID,
	}); err != nil {
		if db.IsNotFound(err) {
			return httpx.NotFound("maintenance item")
		}
		return httpx.Internal(fmt.Errorf("delete maintenance item: %w", err))
	}
	return nil
}
