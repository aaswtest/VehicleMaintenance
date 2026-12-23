package identity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/testdb"
)

func rotationFixture(t *testing.T) (*Service, *Session) {
	t.Helper()
	s := NewService(testdb.Open(t), config.Auth{JWTSecret: bytes.Repeat([]byte{3}, 48), AccessTokenTTL: time.Hour, RefreshTokenTTL: time.Hour})
	session, err := s.Register(t.Context(), uuid.NewString()+"@example.com", uuid.NewString(), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return s, session
}

func activeSessions(t *testing.T, s *Service, id uuid.UUID) int {
	t.Helper()
	var n int
	if err := s.store.Pool.QueryRow(t.Context(), "SELECT count(*) FROM refresh_tokens WHERE account_id=$1 AND revoked_at IS NULL", id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestConcurrentRefreshReplay(t *testing.T) {
	s, session := rotationFixture(t)
	start := make(chan struct{})
	results := make(chan error, 6)
	for range cap(results) {
		go func() {
			<-start
			_, err := s.Refresh(t.Context(), session.RefreshToken, "test")
			results <- err
		}()
	}
	close(start)
	successes := 0
	for range cap(results) {
		err := <-results
		if err == nil {
			successes++
			continue
		}
		var apiErr *httpx.Error
		if !errors.As(err, &apiErr) || apiErr.Status != 401 {
			t.Errorf("unexpected refresh failure %v", err)
		}
	}
	if successes != 1 || activeSessions(t, s, session.Account.ID) != 0 {
		t.Fatalf("expected one rotation and committed replay revocation, got %d rotations", successes)
	}
}

func TestLogoutRacingRefresh(t *testing.T) {
	for _, all := range []bool{false, true} {
		t.Run(fmt.Sprintf("all=%t", all), func(t *testing.T) {
			s, session := rotationFixture(t)
			result := make(chan error, 1)
			go func() {
				if all {
					result <- s.LogoutEverywhere(t.Context(), session.Account.ID)
				} else {
					result <- s.Logout(t.Context(), session.RefreshToken)
				}
			}()
			_, err := s.Refresh(t.Context(), session.RefreshToken, "test")
			if logoutErr := <-result; logoutErr != nil {
				t.Fatal(logoutErr)
			}
			var apiErr *httpx.Error
			if err != nil && (!errors.As(err, &apiErr) || apiErr.Status != 401) {
				t.Fatal(err)
			}
			if activeSessions(t, s, session.Account.ID) != 0 {
				t.Fatal("logout left a successor active")
			}
		})
	}
}

func TestFailedRotationRollsBackSuccessor(t *testing.T) {
	s, session := rotationFixture(t)
	ctx := t.Context()
	// On the disposable test database, force the predecessor update to fail
	// after the successor insert. Limit the constraint to this random account.
	name := "fail_rotation_" + session.Account.ID.String()
	ddl := fmt.Sprintf(`ALTER TABLE refresh_tokens ADD CONSTRAINT "%s" CHECK (account_id <> '%s' OR rotated_to IS NULL) NOT VALID`, name, session.Account.ID)
	if _, err := s.store.Pool.Exec(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := s.store.Pool.Exec(context.Background(), fmt.Sprintf(`ALTER TABLE refresh_tokens DROP CONSTRAINT "%s"`, name)); err != nil {
			t.Error(err)
		}
	}()
	if _, err := s.Refresh(ctx, session.RefreshToken, "test"); err == nil {
		t.Fatal("expected rotation failure")
	}
	if activeSessions(t, s, session.Account.ID) != 1 {
		t.Fatal("successor escaped rollback")
	}
	row, err := s.store.GetRefreshTokenByHash(ctx, hashRefreshToken(session.RefreshToken))
	if err != nil || row.RevokedAt != nil || row.RotatedTo != nil {
		t.Fatal("original token lost")
	}
}
