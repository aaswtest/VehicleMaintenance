// Package attachments manages vehicle photos and receipt files. Phase 1 stores
// and serves them; Phase 3 adds the OCR pipeline behind the same upload flow.
package attachments

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Service struct {
	store   *db.Store
	objects *ObjectStore
}

func NewService(store *db.Store, objects *ObjectStore) *Service {
	return &Service{store: store, objects: objects}
}

type Attachment struct {
	ID               uuid.UUID  `json:"id"`
	VehicleID        *uuid.UUID `json:"vehicle_id"`
	ServiceRecordID  *uuid.UUID `json:"service_record_id"`
	Kind             string     `json:"kind"`
	Mime             string     `json:"mime"`
	ByteSize         int64      `json:"byte_size"`
	OriginalFilename string     `json:"original_filename"`
	Status           string     `json:"status"`
	DownloadURL      string     `json:"download_url,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

func toAttachment(row sqlcgen.Attachment) Attachment {
	return Attachment{
		ID:               row.ID,
		VehicleID:        row.VehicleID,
		ServiceRecordID:  row.ServiceRecordID,
		Kind:             row.Kind,
		Mime:             row.Mime,
		ByteSize:         row.ByteSize,
		OriginalFilename: row.OriginalFilename,
		Status:           row.Status,
		CreatedAt:        row.CreatedAt,
	}
}

// UploadTicket is what the client needs to complete an upload itself.
type UploadTicket struct {
	Attachment Attachment `json:"attachment"`
	UploadURL  string     `json:"upload_url"`
	ExpiresAt  time.Time  `json:"expires_at"`
	// The client must send this exact Content-Type on the PUT: it is part of
	// what the URL was signed over, so any other value is rejected by S3.
	ContentType string `json:"content_type"`
	// Send these on PUT with an exact-length body. Browsers set Content-Length.
	RequiredHeaders map[string]string `json:"required_headers"`
}

type CreateInput struct {
	ID               *uuid.UUID `json:"id"`
	VehicleID        *uuid.UUID `json:"vehicle_id"`
	ServiceRecordID  *uuid.UUID `json:"service_record_id"`
	Kind             string     `json:"kind"`
	Mime             string     `json:"mime"`
	ByteSize         int64      `json:"byte_size"`
	SHA256           string     `json:"sha256"`
	OriginalFilename string     `json:"original_filename"`
}

// Limits are generous enough for a phone photo of a service invoice but bounded
// so a single upload cannot dominate the storage budget (§12).
const (
	maxAttachmentBytes = 25 << 20 // 25 MiB
)

var allowedMimes = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/heic":      ".heic",
	"image/webp":      ".webp",
	"application/pdf": ".pdf",
}

func (s *Service) CreateUpload(ctx context.Context, accountID uuid.UUID, in CreateInput) (*UploadTicket, error) {
	if !s.objects.Enabled() {
		return nil, &httpx.Error{
			Status:  http.StatusNotImplemented,
			Code:    "storage_not_configured",
			Message: "File storage is not configured on this server.",
		}
	}

	fields := map[string]string{}

	switch in.Kind {
	case "vehicle_photo", "receipt", "document":
	default:
		fields["kind"] = "Must be vehicle_photo, receipt or document."
	}

	in.Mime = strings.ToLower(strings.TrimSpace(in.Mime))
	extension, mimeOK := allowedMimes[in.Mime]
	if !mimeOK {
		fields["mime"] = "Must be a JPEG, PNG, HEIC, WebP or PDF."
	}
	if in.ByteSize <= 0 {
		fields["byte_size"] = "Required."
	} else if in.ByteSize > maxAttachmentBytes {
		fields["byte_size"] = "Must be 25 MB or smaller."
	}
	if in.VehicleID == nil && in.ServiceRecordID == nil {
		fields["vehicle_id"] = "Attach to a vehicle or a service record."
	}

	var digest []byte
	if in.SHA256 != "" {
		decoded, err := hex.DecodeString(in.SHA256)
		if err != nil || len(decoded) != 32 {
			fields["sha256"] = "Must be a hex-encoded SHA-256 digest."
		} else {
			digest = decoded
		}
	}
	if len(fields) > 0 {
		return nil, httpx.Invalid(fields)
	}

	// Verify ownership of whatever this is being attached to before signing a URL.
	if in.VehicleID != nil {
		if _, err := s.store.GetVehicle(ctx, sqlcgen.GetVehicleParams{ID: *in.VehicleID, AccountID: accountID}); err != nil {
			if db.IsNotFound(err) {
				return nil, httpx.NotFound("vehicle")
			}
			return nil, httpx.Internal(fmt.Errorf("verify vehicle: %w", err))
		}
	}
	if in.ServiceRecordID != nil {
		if _, err := s.store.GetServiceRecord(ctx, sqlcgen.GetServiceRecordParams{ID: *in.ServiceRecordID, AccountID: accountID}); err != nil {
			if db.IsNotFound(err) {
				return nil, httpx.NotFound("service record")
			}
			return nil, httpx.Internal(fmt.Errorf("verify service record: %w", err))
		}
	}

	id := uuid.New()
	if in.ID != nil {
		id = *in.ID
	}
	// Keyed by account so a bucket-wide lifecycle rule and a GDPR delete can both
	// work on a prefix (§13).
	objectKey := path.Join("accounts", accountID.String(), in.Kind, id.String()+extension)

	row, err := s.store.CreateAttachment(ctx, sqlcgen.CreateAttachmentParams{
		ID:               id,
		AccountID:        accountID,
		VehicleID:        in.VehicleID,
		ServiceRecordID:  in.ServiceRecordID,
		Kind:             in.Kind,
		ObjectKey:        objectKey,
		Mime:             in.Mime,
		ByteSize:         in.ByteSize,
		Sha256:           digest,
		OriginalFilename: truncate(strings.TrimSpace(in.OriginalFilename), 255),
	})
	if err != nil {
		if db.IsUniqueViolation(err, "attachments_object_key_key") {
			return nil, httpx.Conflict("attachment_exists", "That attachment id has already been used.")
		}
		return nil, httpx.Internal(fmt.Errorf("create attachment: %w", err))
	}

	uploadURL, expiresAt, err := s.objects.PresignUpload(ctx, objectKey, in.Mime, in.ByteSize)
	if err != nil {
		return nil, httpx.Internal(err)
	}

	return &UploadTicket{
		Attachment:      toAttachment(row),
		UploadURL:       uploadURL,
		ExpiresAt:       expiresAt,
		ContentType:     in.Mime,
		RequiredHeaders: map[string]string{"If-None-Match": "*", "Content-Type": in.Mime},
	}, nil
}

// MarkUploaded is called by the client once its PUT succeeds. The size is read
// back from object storage rather than trusted from the client, so the row
// cannot claim a file that was never stored.
func (s *Service) MarkUploaded(ctx context.Context, accountID, attachmentID uuid.UUID) (*Attachment, error) {
	row, err := s.store.GetAttachment(ctx, sqlcgen.GetAttachmentParams{ID: attachmentID, AccountID: accountID})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("attachment")
		}
		return nil, httpx.Internal(fmt.Errorf("get attachment: %w", err))
	}

	if row.Status == "uploaded" {
		out := toAttachment(row)
		return &out, nil
	}
	if row.Status != "pending" {
		return nil, httpx.Conflict("upload_closed", "Request a new upload ticket.")
	}
	size, err := s.objects.HeadObject(ctx, row.ObjectKey)
	if err != nil {
		return nil, httpx.BadRequest("upload_not_found",
			"That file has not finished uploading yet.").WithCause(err)
	}

	if size <= 0 || size > maxAttachmentBytes || size != row.ByteSize {
		// Do not remove the object until any outstanding write URL has expired.
		if err := s.store.RejectAttachment(ctx, sqlcgen.RejectAttachmentParams{ID: row.ID, AccountID: accountID}); err != nil {
			return nil, httpx.Internal(err)
		}
		return nil, httpx.Invalid(map[string]string{"byte_size": "The stored size must match the declared size and be at most 25 MiB."})
	}
	updated, err := s.store.MarkAttachmentUploaded(ctx, sqlcgen.MarkAttachmentUploadedParams{
		ID: attachmentID, AccountID: accountID,
	})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.Conflict("upload_closed", "This upload has already closed.")
		}
		return nil, httpx.Internal(fmt.Errorf("mark attachment uploaded: %w", err))
	}

	out := toAttachment(updated)
	return &out, nil
}

// Get returns the attachment with a fresh download URL.
func (s *Service) Get(ctx context.Context, accountID, attachmentID uuid.UUID) (*Attachment, error) {
	row, err := s.store.GetAttachment(ctx, sqlcgen.GetAttachmentParams{ID: attachmentID, AccountID: accountID})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("attachment")
		}
		return nil, httpx.Internal(fmt.Errorf("get attachment: %w", err))
	}

	out := toAttachment(row)
	s.attachDownloadURL(ctx, &out, row.ObjectKey, row.Status)
	return &out, nil
}

func (s *Service) ListForVehicle(ctx context.Context, accountID, vehicleID uuid.UUID) ([]Attachment, error) {
	rows, err := s.store.ListAttachmentsForVehicle(ctx, sqlcgen.ListAttachmentsForVehicleParams{
		VehicleID: &vehicleID, AccountID: accountID,
	})
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list vehicle attachments: %w", err))
	}
	out := make([]Attachment, 0, len(rows))
	for _, row := range rows {
		item := toAttachment(row)
		s.attachDownloadURL(ctx, &item, row.ObjectKey, row.Status)
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) ListForServiceRecord(ctx context.Context, accountID, recordID uuid.UUID) ([]Attachment, error) {
	rows, err := s.store.ListAttachmentsForServiceRecord(ctx, sqlcgen.ListAttachmentsForServiceRecordParams{
		ServiceRecordID: &recordID, AccountID: accountID,
	})
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("list record attachments: %w", err))
	}
	out := make([]Attachment, 0, len(rows))
	for _, row := range rows {
		item := toAttachment(row)
		s.attachDownloadURL(ctx, &item, row.ObjectKey, row.Status)
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) Delete(ctx context.Context, accountID, attachmentID uuid.UUID) error {
	row, err := s.store.SoftDeleteAttachment(ctx, sqlcgen.SoftDeleteAttachmentParams{
		ID: attachmentID, AccountID: accountID,
	})
	if err != nil {
		if db.IsNotFound(err) {
			return httpx.NotFound("attachment")
		}
		return httpx.Internal(fmt.Errorf("delete attachment: %w", err))
	}

	// The row is already tombstoned, so a storage failure here is an orphaned
	// object to sweep up later, not a user-visible error.
	if s.objects.Enabled() {
		if err := s.objects.DeleteObject(ctx, row.ObjectKey); err != nil {
			slog.WarnContext(ctx, "attachment row deleted but object remains",
				"error", err, "object_key", row.ObjectKey)
		}
	}
	return nil
}

// SetVehiclePhoto points a vehicle at one of its uploaded photos.
func (s *Service) SetVehiclePhoto(ctx context.Context, accountID, vehicleID uuid.UUID, attachmentID *uuid.UUID) error {
	if attachmentID != nil {
		row, err := s.store.GetAttachment(ctx, sqlcgen.GetAttachmentParams{ID: *attachmentID, AccountID: accountID})
		if err != nil {
			if db.IsNotFound(err) {
				return httpx.NotFound("attachment")
			}
			return httpx.Internal(fmt.Errorf("get attachment: %w", err))
		}
		if row.Kind != "vehicle_photo" {
			return httpx.BadRequest("wrong_attachment_kind", "That attachment is not a vehicle photo.")
		}
		if row.Status != "uploaded" {
			return httpx.BadRequest("upload_incomplete", "That photo has not finished uploading.")
		}
	}

	if _, err := s.store.SetVehiclePhoto(ctx, sqlcgen.SetVehiclePhotoParams{
		ID: vehicleID, AccountID: accountID, PhotoAttachmentID: attachmentID,
	}); err != nil {
		if db.IsNotFound(err) {
			return httpx.NotFound("vehicle")
		}
		return httpx.Internal(fmt.Errorf("set vehicle photo: %w", err))
	}
	return nil
}

// attachDownloadURL fills in a read URL, leaving it blank if signing fails so a
// storage hiccup degrades to a missing thumbnail rather than a failed page.
func (s *Service) attachDownloadURL(ctx context.Context, item *Attachment, objectKey, status string) {
	if !s.objects.Enabled() || status != "uploaded" {
		return
	}
	url, _, err := s.objects.PresignDownload(ctx, objectKey)
	if err != nil {
		slog.WarnContext(ctx, "could not presign download", "error", err, "object_key", objectKey)
		return
	}
	item.DownloadURL = url
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

// CleanupUploads only removes unconfirmed files after the write ticket expires.
// A failed deletion leaves the failed row visible to the next sweep.
func (s *Service) CleanupUploads(ctx context.Context) error {
	if !s.objects.Enabled() {
		return nil
	}
	rows, err := s.store.ClaimExpiredUploads(ctx, time.Now().Add(-uploadURLTTL-15*time.Minute))
	if err != nil {
		return err
	}
	var lastErr error
	for _, row := range rows {
		if err := s.objects.DeleteObject(ctx, row.ObjectKey); err != nil {
			lastErr = err
			continue
		}
		if err := s.store.FinishUploadCleanup(ctx, row.ID); err != nil {
			lastErr = err
		}
	}
	return lastErr
}
