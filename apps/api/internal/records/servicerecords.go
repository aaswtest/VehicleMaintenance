package records

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

// PartLineInput is one line of an inline part list. Omitting a line that
// previously existed deletes it, which is what makes the record form behave like
// a document rather than a set of separate resources.
type PartLineInput struct {
	ID            *uuid.UUID `json:"id"`
	Description   string     `json:"description"`
	PartNumber    string     `json:"part_number"`
	QuantityMilli int64      `json:"quantity_milli"`
	UnitCostCents int64      `json:"unit_cost_cents"`
	Position      int32      `json:"position"`
}

type ServiceRecordInput struct {
	ID             *uuid.UUID      `json:"id"`
	PerformedOn    httpx.Date      `json:"performed_on"`
	OdometerMeters *int64          `json:"odometer_meters"`
	PerformedBy    string          `json:"performed_by"`
	Vendor         string          `json:"vendor"`
	LaborCostCents int64           `json:"labor_cost_cents"`
	Currency       string          `json:"currency"`
	Notes          string          `json:"notes"`
	MaintItemIDs   []uuid.UUID     `json:"maint_item_ids"`
	PartLines      []PartLineInput `json:"part_lines"`
	// Confirm immediately rather than leaving the record as a draft. The web form
	// sets this; Phase 3's receipt flow will not, because a parsed receipt must be
	// reviewed first.
	Confirm bool `json:"confirm"`
}

type ServiceRecordPatch struct {
	PerformedOn    *httpx.Date      `json:"performed_on"`
	OdometerMeters *int64           `json:"odometer_meters"`
	ClearOdometer  bool             `json:"clear_odometer"`
	PerformedBy    *string          `json:"performed_by"`
	Vendor         *string          `json:"vendor"`
	LaborCostCents *int64           `json:"labor_cost_cents"`
	Currency       *string          `json:"currency"`
	Notes          *string          `json:"notes"`
	MaintItemIDs   *[]uuid.UUID     `json:"maint_item_ids"`
	PartLines      *[]PartLineInput `json:"part_lines"`
}

// --- reads ---

func (s *Service) ListServiceRecords(ctx context.Context, accountID, vehicleID uuid.UUID) ([]ServiceRecord, error) {
	rows, err := s.store.ListServiceRecords(ctx, sqlcgen.ListServiceRecordsParams{
		VehicleID: vehicleID, AccountID: accountID,
	})
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list service records: %w", err))
	}
	if len(rows) == 0 {
		return []ServiceRecord{}, nil
	}

	// Two batched lookups rather than two per record.
	recordIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		recordIDs = append(recordIDs, row.ID)
	}

	linkRows, err := s.store.ListServiceRecordItemsForRecords(ctx, recordIDs)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list record links: %w", err))
	}
	linksByRecord := map[uuid.UUID][]uuid.UUID{}
	for _, link := range linkRows {
		linksByRecord[link.ServiceRecordID] = append(linksByRecord[link.ServiceRecordID], link.MaintItemID)
	}

	lineRows, err := s.store.ListPartLinesForRecords(ctx, recordIDs)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list part lines: %w", err))
	}
	linesByRecord := map[uuid.UUID][]PartLine{}
	for _, line := range lineRows {
		linesByRecord[line.ServiceRecordID] = append(linesByRecord[line.ServiceRecordID], toPartLine(line))
	}

	out := make([]ServiceRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, toServiceRecord(row, linksByRecord[row.ID], linesByRecord[row.ID]))
	}
	return out, nil
}

func (s *Service) GetServiceRecord(ctx context.Context, accountID, recordID uuid.UUID) (*ServiceRecord, error) {
	row, err := s.store.GetServiceRecord(ctx, sqlcgen.GetServiceRecordParams{ID: recordID, AccountID: accountID})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("service record")
		}
		return nil, httpx.Internal(fmt.Errorf("get service record: %w", err))
	}
	return s.hydrate(ctx, s.store.Queries, row)
}

func (s *Service) hydrate(ctx context.Context, q *sqlcgen.Queries, row sqlcgen.ServiceRecord) (*ServiceRecord, error) {
	itemIDs, err := q.ListServiceRecordItemIDs(ctx, row.ID)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list record items: %w", err))
	}
	lineRows, err := q.ListPartLines(ctx, row.ID)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list part lines: %w", err))
	}
	lines := make([]PartLine, 0, len(lineRows))
	for _, line := range lineRows {
		lines = append(lines, toPartLine(line))
	}
	record := toServiceRecord(row, itemIDs, lines)
	return &record, nil
}

// --- writes ---

func (s *Service) CreateServiceRecord(ctx context.Context, accountID, vehicleID uuid.UUID, in ServiceRecordInput) (*ServiceRecord, error) {
	if err := validateRecordInput(in); err != nil {
		return nil, err
	}

	id := uuid.New()
	if in.ID != nil {
		id = *in.ID
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "USD"
	}

	var out *ServiceRecord
	err := s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		row, err := q.UpsertServiceRecord(ctx, sqlcgen.UpsertServiceRecordParams{
			ID:             id,
			AccountID:      accountID,
			VehicleID:      vehicleID,
			PerformedOn:    in.PerformedOn.Time,
			OdometerMeters: in.OdometerMeters,
			PerformedBy:    strings.TrimSpace(in.PerformedBy),
			Vendor:         strings.TrimSpace(in.Vendor),
			LaborCostCents: in.LaborCostCents,
			Currency:       currency,
			Notes:          strings.TrimSpace(in.Notes),
		})
		if err != nil {
			return fmt.Errorf("upsert service record: %w", err)
		}
		if row.ID == uuid.Nil {
			return httpx.Conflict("id_taken", "That service record id is already in use.")
		}

		if err := s.replaceLinks(ctx, q, accountID, row.ID, in.MaintItemIDs); err != nil {
			return err
		}
		if err := s.replacePartLines(ctx, q, accountID, row.ID, currency, in.PartLines); err != nil {
			return err
		}

		row, err = q.RecomputeServiceRecordTotal(ctx, row.ID)
		if err != nil {
			return fmt.Errorf("recompute record total: %w", err)
		}

		if in.Confirm {
			row, err = s.confirmInTx(ctx, q, accountID, row)
			if err != nil {
				return err
			}
		}

		out, err = s.hydrate(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, wrapTxError(err, "create service record")
	}
	return out, nil
}

func (s *Service) UpdateServiceRecord(ctx context.Context, accountID, recordID uuid.UUID, patch ServiceRecordPatch) (*ServiceRecord, error) {
	fields := map[string]string{}
	if patch.PerformedOn != nil && patch.PerformedOn.IsZero() {
		fields["performed_on"] = "Required."
	}
	if patch.LaborCostCents != nil && *patch.LaborCostCents < 0 {
		fields["labor_cost_cents"] = "Must not be negative."
	}
	if patch.OdometerMeters != nil && *patch.OdometerMeters < 0 {
		fields["odometer_meters"] = "Must not be negative."
	}
	if patch.PartLines != nil {
		for i, line := range *patch.PartLines {
			if err := validatePartLine(i, line, fields); err != nil {
				return nil, err
			}
		}
	}
	if len(fields) > 0 {
		return nil, httpx.Invalid(fields)
	}

	var performedOn *time.Time
	if patch.PerformedOn != nil {
		performedOn = patch.PerformedOn.TimePtr()
	}
	if patch.Currency != nil {
		code := strings.ToUpper(strings.TrimSpace(*patch.Currency))
		patch.Currency = &code
	}

	var out *ServiceRecord
	err := s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		row, err := q.UpdateServiceRecord(ctx, sqlcgen.UpdateServiceRecordParams{
			ID:             recordID,
			AccountID:      accountID,
			PerformedOn:    performedOn,
			ClearOdometer:  patch.ClearOdometer,
			OdometerMeters: patch.OdometerMeters,
			PerformedBy:    patch.PerformedBy,
			Vendor:         patch.Vendor,
			LaborCostCents: patch.LaborCostCents,
			Currency:       patch.Currency,
			Notes:          patch.Notes,
		})
		if err != nil {
			if db.IsNotFound(err) {
				return httpx.NotFound("service record")
			}
			return fmt.Errorf("update service record: %w", err)
		}

		if patch.MaintItemIDs != nil {
			if err := s.replaceLinks(ctx, q, accountID, row.ID, *patch.MaintItemIDs); err != nil {
				return err
			}
		}
		if patch.PartLines != nil {
			if err := s.replacePartLines(ctx, q, accountID, row.ID, row.Currency, *patch.PartLines); err != nil {
				return err
			}
		}

		row, err = q.RecomputeServiceRecordTotal(ctx, row.ID)
		if err != nil {
			return fmt.Errorf("recompute record total: %w", err)
		}

		// Editing a confirmed record moves the derived values with it: the
		// odometer reading it contributed and the "last done" on every item it
		// satisfies, including any it no longer satisfies.
		if row.State == "confirmed" {
			if _, err := s.confirmInTx(ctx, q, accountID, row); err != nil {
				return err
			}
			row, err = q.GetServiceRecord(ctx, sqlcgen.GetServiceRecordParams{ID: row.ID, AccountID: accountID})
			if err != nil {
				return fmt.Errorf("reload service record: %w", err)
			}
		}

		out, err = s.hydrate(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, wrapTxError(err, "update service record")
	}
	return out, nil
}

func (s *Service) DeleteServiceRecord(ctx context.Context, accountID, recordID uuid.UUID) error {
	err := s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		affected, err := q.ListServiceRecordItemIDs(ctx, recordID)
		if err != nil {
			return fmt.Errorf("list record items: %w", err)
		}

		row, err := q.SoftDeleteServiceRecord(ctx, sqlcgen.SoftDeleteServiceRecordParams{
			ID: recordID, AccountID: accountID,
		})
		if err != nil {
			if db.IsNotFound(err) {
				return httpx.NotFound("service record")
			}
			return fmt.Errorf("delete service record: %w", err)
		}

		if err := q.SoftDeleteReadingsForServiceRecord(ctx, &row.ID); err != nil {
			return fmt.Errorf("delete derived readings: %w", err)
		}
		if _, err := q.RecomputeVehicleOdometer(ctx, row.VehicleID); err != nil {
			return fmt.Errorf("recompute odometer: %w", err)
		}
		if len(affected) > 0 {
			if err := q.RecomputeMaintItemsLastDone(ctx, affected); err != nil {
				return fmt.Errorf("recompute last done: %w", err)
			}
		}
		return nil
	})
	return wrapTxError(err, "delete service record")
}

// Confirm promotes a draft to a confirmed record. This is the moment the record
// becomes truth: it resets the maintenance items it satisfies and contributes an
// odometer reading.
func (s *Service) Confirm(ctx context.Context, accountID, recordID uuid.UUID) (*ServiceRecord, error) {
	var out *ServiceRecord
	err := s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		row, err := q.GetServiceRecord(ctx, sqlcgen.GetServiceRecordParams{ID: recordID, AccountID: accountID})
		if err != nil {
			if db.IsNotFound(err) {
				return httpx.NotFound("service record")
			}
			return fmt.Errorf("get service record: %w", err)
		}
		row, err = s.confirmInTx(ctx, q, accountID, row)
		if err != nil {
			return err
		}
		out, err = s.hydrate(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, wrapTxError(err, "confirm service record")
	}
	return out, nil
}

// Unconfirm returns a record to draft and withdraws everything it contributed.
func (s *Service) Unconfirm(ctx context.Context, accountID, recordID uuid.UUID) (*ServiceRecord, error) {
	var out *ServiceRecord
	err := s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		row, err := q.UnconfirmServiceRecord(ctx, sqlcgen.UnconfirmServiceRecordParams{
			ID: recordID, AccountID: accountID,
		})
		if err != nil {
			if db.IsNotFound(err) {
				return httpx.NotFound("service record")
			}
			return fmt.Errorf("unconfirm service record: %w", err)
		}

		if err := q.SoftDeleteReadingsForServiceRecord(ctx, &row.ID); err != nil {
			return fmt.Errorf("delete derived readings: %w", err)
		}
		if _, err := q.RecomputeVehicleOdometer(ctx, row.VehicleID); err != nil {
			return fmt.Errorf("recompute odometer: %w", err)
		}

		itemIDs, err := q.ListServiceRecordItemIDs(ctx, row.ID)
		if err != nil {
			return fmt.Errorf("list record items: %w", err)
		}
		if len(itemIDs) > 0 {
			if err := q.RecomputeMaintItemsLastDone(ctx, itemIDs); err != nil {
				return fmt.Errorf("recompute last done: %w", err)
			}
		}

		out, err = s.hydrate(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, wrapTxError(err, "unconfirm service record")
	}
	return out, nil
}

// --- internals ---

// confirmInTx marks the record confirmed and refreshes every derived value that
// depends on it. Safe to call on an already-confirmed record, which is what
// makes editing one cheap.
func (s *Service) confirmInTx(ctx context.Context, q *sqlcgen.Queries, accountID uuid.UUID, row sqlcgen.ServiceRecord) (sqlcgen.ServiceRecord, error) {
	confirmed, err := q.ConfirmServiceRecord(ctx, sqlcgen.ConfirmServiceRecordParams{
		ID: row.ID, AccountID: accountID,
	})
	if err != nil {
		return row, fmt.Errorf("confirm service record: %w", err)
	}

	// The odometer the record carries becomes a reading in its own right, so a
	// backfilled history seeds the mileage curve (§01). The id is derived from
	// the record id, so re-confirming converges on one row instead of piling up
	// tombstones.
	if confirmed.OdometerMeters != nil {
		readingID := uuid.NewSHA1(uuid.NameSpaceOID, append([]byte("service-record-odometer:"), confirmed.ID[:]...))
		if _, err := q.UpsertOdometerReading(ctx, sqlcgen.UpsertOdometerReadingParams{
			ID:              readingID,
			AccountID:       accountID,
			VehicleID:       confirmed.VehicleID,
			RecordedOn:      confirmed.PerformedOn,
			OdometerMeters:  *confirmed.OdometerMeters,
			Source:          "service_record",
			ServiceRecordID: &confirmed.ID,
			Note:            "",
		}); err != nil {
			return confirmed, fmt.Errorf("record odometer from service: %w", err)
		}
	} else {
		if err := q.SoftDeleteReadingsForServiceRecord(ctx, &confirmed.ID); err != nil {
			return confirmed, fmt.Errorf("clear derived readings: %w", err)
		}
	}

	if _, err := q.RecomputeVehicleOdometer(ctx, confirmed.VehicleID); err != nil {
		return confirmed, fmt.Errorf("recompute odometer: %w", err)
	}

	itemIDs, err := q.ListServiceRecordItemIDs(ctx, confirmed.ID)
	if err != nil {
		return confirmed, fmt.Errorf("list record items: %w", err)
	}
	if len(itemIDs) > 0 {
		if err := q.RecomputeMaintItemsLastDone(ctx, itemIDs); err != nil {
			return confirmed, fmt.Errorf("recompute last done: %w", err)
		}
	}
	return confirmed, nil
}

// replaceLinks makes the record satisfy exactly itemIDs, recomputing the derived
// "last done" for items on both sides of the change so an item that was dropped
// is reset too.
func (s *Service) replaceLinks(ctx context.Context, q *sqlcgen.Queries, accountID, recordID uuid.UUID, itemIDs []uuid.UUID) error {
	previous, err := q.ListServiceRecordItemIDs(ctx, recordID)
	if err != nil {
		return fmt.Errorf("list existing record items: %w", err)
	}

	if err := q.ReplaceServiceRecordItems(ctx, recordID); err != nil {
		return fmt.Errorf("clear record items: %w", err)
	}

	seen := map[uuid.UUID]bool{}
	for _, itemID := range itemIDs {
		if seen[itemID] {
			continue
		}
		seen[itemID] = true

		// Confirms both that the item exists and that this account owns it,
		// which is what stops a crafted id from linking to someone else's row.
		if _, err := q.GetMaintItem(ctx, sqlcgen.GetMaintItemParams{ID: itemID, AccountID: accountID}); err != nil {
			if db.IsNotFound(err) {
				return httpx.Invalid(map[string]string{
					"maint_item_ids": fmt.Sprintf("%s is not a maintenance item on this garage.", itemID),
				})
			}
			return fmt.Errorf("verify maintenance item: %w", err)
		}
		if err := q.AddServiceRecordItem(ctx, sqlcgen.AddServiceRecordItemParams{
			ServiceRecordID: recordID, MaintItemID: itemID, AccountID: accountID,
		}); err != nil {
			return fmt.Errorf("link maintenance item: %w", err)
		}
	}

	affected := append(previous, itemIDs...)
	if len(affected) > 0 {
		if err := q.RecomputeMaintItemsLastDone(ctx, affected); err != nil {
			return fmt.Errorf("recompute last done: %w", err)
		}
	}
	return nil
}

func (s *Service) replacePartLines(ctx context.Context, q *sqlcgen.Queries, accountID, recordID uuid.UUID, currency string, lines []PartLineInput) error {
	keep := make([]uuid.UUID, 0, len(lines))
	for i, line := range lines {
		id := uuid.New()
		if line.ID != nil {
			id = *line.ID
		}
		quantity := line.QuantityMilli
		if quantity == 0 {
			quantity = 1000 // a bare line means one of something
		}
		if _, err := q.UpsertPartLine(ctx, sqlcgen.UpsertPartLineParams{
			ID:              id,
			AccountID:       accountID,
			ServiceRecordID: recordID,
			Description:     strings.TrimSpace(line.Description),
			PartNumber:      strings.TrimSpace(line.PartNumber),
			QuantityMilli:   quantity,
			UnitCostCents:   line.UnitCostCents,
			Currency:        currency,
			Position:        int32(i),
		}); err != nil {
			return fmt.Errorf("upsert part line: %w", err)
		}
		keep = append(keep, id)
	}

	if err := q.SoftDeletePartLinesNotIn(ctx, sqlcgen.SoftDeletePartLinesNotInParams{
		ServiceRecordID: recordID, KeepIds: keep,
	}); err != nil {
		return fmt.Errorf("prune part lines: %w", err)
	}
	return nil
}

// --- validation ---

func validateRecordInput(in ServiceRecordInput) error {
	fields := map[string]string{}

	if in.PerformedOn.IsZero() {
		fields["performed_on"] = "Required."
	} else if in.PerformedOn.Time.After(time.Now().UTC().AddDate(0, 0, 1)) {
		fields["performed_on"] = "Cannot be in the future."
	}
	if in.LaborCostCents < 0 {
		fields["labor_cost_cents"] = "Must not be negative."
	}
	if in.OdometerMeters != nil && *in.OdometerMeters < 0 {
		fields["odometer_meters"] = "Must not be negative."
	}
	if utf8.RuneCountInString(in.PerformedBy) > 200 {
		fields["performed_by"] = "Must be 200 characters or fewer."
	}
	for i, line := range in.PartLines {
		if err := validatePartLine(i, line, fields); err != nil {
			return err
		}
	}
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}
	return nil
}

func validatePartLine(index int, line PartLineInput, fields map[string]string) error {
	key := fmt.Sprintf("part_lines.%d", index)
	if strings.TrimSpace(line.Description) == "" {
		fields[key+".description"] = "Required."
	}
	if line.QuantityMilli < 0 {
		fields[key+".quantity_milli"] = "Must be greater than zero."
	}
	if line.UnitCostCents < 0 {
		fields[key+".unit_cost_cents"] = "Must not be negative."
	}
	return nil
}

// wrapTxError keeps an httpx.Error raised inside a transaction intact rather
// than burying it in a 500.
func wrapTxError(err error, action string) error {
	if err == nil {
		return nil
	}
	var apiErr *httpx.Error
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return httpx.Internal(fmt.Errorf("%s: %w", action, err))
}
