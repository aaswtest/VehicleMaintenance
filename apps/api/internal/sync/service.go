// Package sync serves the delta endpoint.
//
// Phase 1's web client is online-only and does not use it, but the endpoint
// ships now so its contract is settled — client-generated ids, tombstones and a
// keyset cursor — and the Phase 4 iOS app can add a local mirror without any
// server change (§09).
package sync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Service struct{ store *db.Store }

func NewService(store *db.Store) *Service { return &Service{store: store} }

// Entity names are part of the wire contract; a client stores one cursor per
// name, so these strings must stay stable.
const (
	entityVehicles         = "vehicles"
	entityOdometerReadings = "odometer_readings"
	entityMaintItems       = "maintenance_items"
	entityServiceRecords   = "service_records"
	entityPartLines        = "part_lines"
	entityAttachments      = "attachments"
)

var allEntities = []string{
	entityVehicles,
	entityOdometerReadings,
	entityMaintItems,
	entityServiceRecords,
	entityPartLines,
	entityAttachments,
}

// position is one entity's place in the keyset scan.
type position struct {
	UpdatedAt time.Time `json:"t"`
	ID        uuid.UUID `json:"i"`
}

type cursor struct {
	Positions map[string]position `json:"p"`
}

// Response is one page of changes.
type Response struct {
	Changes map[string][]json.RawMessage `json:"changes"`
	// Opaque; pass back verbatim on the next call.
	Cursor string `json:"cursor"`
	// True while any entity still has rows past this page. A client should keep
	// calling until it is false before considering itself caught up.
	HasMore bool `json:"has_more"`
	// Server time at the moment the page was produced, for clock-skew display.
	ServerTime time.Time `json:"server_time"`
}

const (
	DefaultLimit = 500
	MaxLimit     = 1000
)

// Pull returns every row changed since the cursor, tombstones included.
func (s *Service) Pull(ctx context.Context, accountID uuid.UUID, rawCursor string, limit int) (*Response, error) {
	cur, err := decodeCursor(rawCursor)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > MaxLimit {
		limit = DefaultLimit
	}

	out := &Response{
		Changes:    map[string][]json.RawMessage{},
		ServerTime: time.Now().UTC(),
	}
	next := cursor{Positions: map[string]position{}}

	for _, entity := range allEntities {
		from := cur.Positions[entity]
		rows, last, err := s.pullEntity(ctx, entity, accountID, from, limit)
		if err != nil {
			return nil, err
		}

		out.Changes[entity] = rows
		if len(rows) == limit {
			out.HasMore = true
		}
		// An entity with no changes keeps its previous position rather than
		// resetting to zero.
		if len(rows) > 0 {
			next.Positions[entity] = last
		} else {
			next.Positions[entity] = from
		}
	}

	encoded, err := encodeCursor(next)
	if err != nil {
		return nil, err
	}
	out.Cursor = encoded
	return out, nil
}

func (s *Service) pullEntity(ctx context.Context, entity string, accountID uuid.UUID, from position, limit int) ([]json.RawMessage, position, error) {
	rows := []json.RawMessage{}
	last := from

	// Each branch marshals the generated row struct directly. The wire shape is
	// therefore the table shape — deleted_at included, which is the whole point.
	switch entity {
	case entityVehicles:
		found, err := s.store.SyncVehicles(ctx, sqlcgen.SyncVehiclesParams{
			AccountID: accountID, SinceUpdatedAt: from.UpdatedAt, SinceID: from.ID, RowLimit: int32(limit),
		})
		if err != nil {
			return nil, last, httpx.Internal(fmt.Errorf("sync vehicles: %w", err))
		}
		for _, row := range found {
			encoded, err := json.Marshal(row)
			if err != nil {
				return nil, last, httpx.Internal(err)
			}
			rows = append(rows, encoded)
			last = position{UpdatedAt: row.UpdatedAt, ID: row.ID}
		}

	case entityOdometerReadings:
		found, err := s.store.SyncOdometerReadings(ctx, sqlcgen.SyncOdometerReadingsParams{
			AccountID: accountID, SinceUpdatedAt: from.UpdatedAt, SinceID: from.ID, RowLimit: int32(limit),
		})
		if err != nil {
			return nil, last, httpx.Internal(fmt.Errorf("sync odometer readings: %w", err))
		}
		for _, row := range found {
			encoded, err := json.Marshal(row)
			if err != nil {
				return nil, last, httpx.Internal(err)
			}
			rows = append(rows, encoded)
			last = position{UpdatedAt: row.UpdatedAt, ID: row.ID}
		}

	case entityMaintItems:
		found, err := s.store.SyncMaintItems(ctx, sqlcgen.SyncMaintItemsParams{
			AccountID: accountID, SinceUpdatedAt: from.UpdatedAt, SinceID: from.ID, RowLimit: int32(limit),
		})
		if err != nil {
			return nil, last, httpx.Internal(fmt.Errorf("sync maintenance items: %w", err))
		}
		for _, row := range found {
			encoded, err := json.Marshal(row)
			if err != nil {
				return nil, last, httpx.Internal(err)
			}
			rows = append(rows, encoded)
			last = position{UpdatedAt: row.UpdatedAt, ID: row.ID}
		}

	case entityServiceRecords:
		found, err := s.store.SyncServiceRecords(ctx, sqlcgen.SyncServiceRecordsParams{
			AccountID: accountID, SinceUpdatedAt: from.UpdatedAt, SinceID: from.ID, RowLimit: int32(limit),
		})
		if err != nil {
			return nil, last, httpx.Internal(fmt.Errorf("sync service records: %w", err))
		}
		for _, row := range found {
			encoded, err := json.Marshal(row)
			if err != nil {
				return nil, last, httpx.Internal(err)
			}
			rows = append(rows, encoded)
			last = position{UpdatedAt: row.UpdatedAt, ID: row.ID}
		}

	case entityPartLines:
		found, err := s.store.SyncPartLines(ctx, sqlcgen.SyncPartLinesParams{
			AccountID: accountID, SinceUpdatedAt: from.UpdatedAt, SinceID: from.ID, RowLimit: int32(limit),
		})
		if err != nil {
			return nil, last, httpx.Internal(fmt.Errorf("sync part lines: %w", err))
		}
		for _, row := range found {
			encoded, err := json.Marshal(row)
			if err != nil {
				return nil, last, httpx.Internal(err)
			}
			rows = append(rows, encoded)
			last = position{UpdatedAt: row.UpdatedAt, ID: row.ID}
		}

	case entityAttachments:
		found, err := s.store.SyncAttachments(ctx, sqlcgen.SyncAttachmentsParams{
			AccountID: accountID, SinceUpdatedAt: from.UpdatedAt, SinceID: from.ID, RowLimit: int32(limit),
		})
		if err != nil {
			return nil, last, httpx.Internal(fmt.Errorf("sync attachments: %w", err))
		}
		for _, row := range found {
			encoded, err := json.Marshal(row)
			if err != nil {
				return nil, last, httpx.Internal(err)
			}
			rows = append(rows, encoded)
			last = position{UpdatedAt: row.UpdatedAt, ID: row.ID}
		}
	}

	return rows, last, nil
}

func encodeCursor(c cursor) (string, error) {
	buf, err := json.Marshal(c)
	if err != nil {
		return "", httpx.Internal(fmt.Errorf("encode cursor: %w", err))
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// decodeCursor treats an empty cursor as "from the beginning", which is how a
// client requests a full initial sync.
func decodeCursor(raw string) (cursor, error) {
	empty := cursor{Positions: map[string]position{}}
	if raw == "" {
		return empty, nil
	}
	buf, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return empty, httpx.BadRequest("invalid_cursor", "That sync cursor is not valid. Omit it to start a full sync.")
	}
	var decoded cursor
	if err := json.Unmarshal(buf, &decoded); err != nil {
		return empty, httpx.BadRequest("invalid_cursor", "That sync cursor is not valid. Omit it to start a full sync.")
	}
	if decoded.Positions == nil {
		decoded.Positions = map[string]position{}
	}
	return decoded, nil
}
