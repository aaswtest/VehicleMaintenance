package attachments

import (
	"bytes"
	"net/http"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/testdb"
)

func TestSignedUploadLimits(t *testing.T) {
	ctx := t.Context()
	objects, err := NewObjectStore(ctx, config.S3{Endpoint: "http://127.0.0.1:9000", Region: "us-east-1", Bucket: "test", AccessKey: "test", SecretKey: uuid.NewString(), UsePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := objects.PresignUpload(ctx, "test", "image/png", maxAttachmentBytes); err != nil {
		t.Fatal(err)
	}
	vehicle := uuid.New()
	for _, size := range []int64{0, -1, maxAttachmentBytes + 1} {
		_, err := NewService(nil, objects).CreateUpload(ctx, uuid.New(), CreateInput{VehicleID: &vehicle, Kind: "receipt", Mime: "image/png", ByteSize: size})
		if err == nil {
			t.Fatal("invalid size accepted")
		}
	}
}

func TestStorageEnforcementAndCleanup(t *testing.T) {
	endpoint := os.Getenv("GARAGE_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("requires a disposable MinIO test bucket")
	}
	store := testdb.Open(t)
	ctx := t.Context()
	objects, err := NewObjectStore(ctx, config.S3{Endpoint: endpoint, Region: "us-east-1", Bucket: "garage-test", AccessKey: "testgarage", SecretKey: os.Getenv("GARAGE_TEST_S3_SECRET"), UsePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(store, objects)
	subject := uuid.NewString()
	acct, err := store.CreateAccount(ctx, sqlcgen.CreateAccountParams{Email: subject + "@example.com", AppleSubject: &subject, DistanceUnit: "mi", Currency: "USD", Locale: "en-US"})
	if err != nil {
		t.Fatal(err)
	}
	vehicle := uuid.New()
	if _, err = store.Pool.Exec(ctx, "INSERT INTO vehicles(id,account_id,nickname) VALUES ($1,$2,'test')", vehicle, acct.ID); err != nil {
		t.Fatal(err)
	}
	create := func() *UploadTicket {
		ticket, err := svc.CreateUpload(ctx, acct.ID, CreateInput{Kind: "receipt", VehicleID: &vehicle, Mime: "image/png", ByteSize: 4})
		if err != nil {
			t.Fatal(err)
		}
		return ticket
	}
	put := func(ticket *UploadTicket, size int, conditional bool) int {
		req, err := http.NewRequestWithContext(ctx, "PUT", ticket.UploadURL, bytes.NewReader(make([]byte, size)))
		if err != nil {
			t.Fatal("bad ticket")
		}
		for k, v := range ticket.RequiredHeaders {
			req.Header.Set(k, v)
		}
		if !conditional {
			req.Header.Del("If-None-Match")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal("storage request failed")
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	ticket := create()
	if code := put(ticket, 5, true); code < 400 {
		t.Fatalf("wrong length accepted: %d", code)
	}
	if code := put(ticket, 4, false); code < 400 {
		t.Fatalf("missing precondition accepted: %d", code)
	}
	if code := put(ticket, 4, true); code != 200 {
		t.Fatalf("valid upload: %d", code)
	}
	id := ticket.Attachment.ID
	if _, err = svc.MarkUploaded(ctx, uuid.New(), id); err == nil {
		t.Fatal("cross-account confirmation")
	}
	for range 2 {
		if row, err := svc.MarkUploaded(ctx, acct.ID, id); err != nil || row.Status != "uploaded" {
			t.Fatalf("confirmation: %v", err)
		}
	}
	if code := put(ticket, 4, true); code != 412 {
		t.Fatalf("overwrite returned %d", code)
	}
	// A deleted ticket can still receive a late PUT until the URL expires.
	late := create()
	if err := svc.Delete(ctx, acct.ID, late.Attachment.ID); err != nil {
		t.Fatal(err)
	}
	if put(late, 4, true) != 200 {
		t.Fatal("late upload setup failed")
	}
	var lateKey string
	if err := store.Pool.QueryRow(ctx, "UPDATE attachments SET created_at=now()-interval '2 hours' WHERE id=$1 RETURNING object_key", late.Attachment.ID).Scan(&lateKey); err != nil {
		t.Fatal(err)
	}
	stale := []string{lateKey}
	for _, declared := range []int64{3, 4} {
		pending := create()
		if put(pending, 4, true) != 200 {
			t.Fatal("upload failed")
		}
		pid := pending.Attachment.ID
		var key string
		err = store.Pool.QueryRow(ctx, "UPDATE attachments SET byte_size=$2, created_at=now()-interval '2 hours' WHERE id=$1 RETURNING object_key", pid, declared).Scan(&key)
		if err != nil {
			t.Fatal(err)
		}
		if declared != 4 {
			if _, err = svc.MarkUploaded(ctx, acct.ID, pid); err == nil {
				t.Fatal("mismatched stored size accepted")
			}
		}
		stale = append(stale, key)
	}
	if err := svc.CleanupUploads(ctx); err != nil {
		t.Fatal(err)
	}
	for _, key := range stale {
		if _, err := objects.HeadObject(ctx, key); err == nil {
			t.Fatal("stale file retained")
		}
	}
	var confirmedKey string
	if err := store.Pool.QueryRow(ctx, "SELECT object_key FROM attachments WHERE id=$1", id).Scan(&confirmedKey); err != nil {
		t.Fatal(err)
	}
	if size, err := objects.HeadObject(ctx, confirmedKey); err != nil || size != 4 {
		t.Fatal("confirmed file lost")
	}
	if item, err := svc.Get(ctx, acct.ID, id); err != nil || item.DownloadURL == "" {
		t.Fatal("valid upload lost")
	}
}
