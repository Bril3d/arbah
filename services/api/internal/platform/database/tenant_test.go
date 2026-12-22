package database_test

import (
	"context"
	"testing"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func TestTenantContextValidate(t *testing.T) {
	validTenant := "11111111-1111-4111-8111-111111111111"
	validUser := "22222222-2222-4222-8222-222222222222"
	validStore := "33333333-3333-4333-8333-333333333333"

	tests := []struct {
		name    string
		tc      database.TenantContext
		wantErr bool
	}{
		{
			name:    "valid tenant only",
			tc:      database.TenantContext{TenantID: validTenant},
			wantErr: false,
		},
		{
			name:    "valid uppercase trimmed UUIDs",
			tc:      database.TenantContext{TenantID: "  11111111-1111-4111-8111-111111111111 ", UserID: validUser, StoreID: validStore},
			wantErr: false,
		},
		{
			name:    "missing tenant ID",
			tc:      database.TenantContext{UserID: validUser, StoreID: validStore},
			wantErr: true,
		},
		{
			name:    "nil zero UUID tenant ID",
			tc:      database.TenantContext{TenantID: "00000000-0000-0000-0000-000000000000"},
			wantErr: true,
		},
		{
			name:    "malformed tenant ID",
			tc:      database.TenantContext{TenantID: "not-a-uuid"},
			wantErr: true,
		},
		{
			name:    "malformed user ID",
			tc:      database.TenantContext{TenantID: validTenant, UserID: "bad-user"},
			wantErr: true,
		},
		{
			name:    "zero user ID",
			tc:      database.TenantContext{TenantID: validTenant, UserID: "00000000-0000-0000-0000-000000000000"},
			wantErr: true,
		},
		{
			name:    "malformed store ID",
			tc:      database.TenantContext{TenantID: validTenant, StoreID: "bad-store"},
			wantErr: true,
		},
		{
			name:    "zero store ID",
			tc:      database.TenantContext{TenantID: validTenant, StoreID: "00000000-0000-0000-0000-000000000000"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.tc.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestWithTenantTxFailsClosedOnNilOrInvalidInput(t *testing.T) {
	var nilDB *database.DB
	err := nilDB.WithTenantTx(context.Background(), database.TenantContext{
		TenantID: "11111111-1111-4111-8111-111111111111",
	}, func(context.Context, pgx.Tx) error {
		return nil
	})
	if err == nil {
		t.Fatal("expected WithTenantTx on nil DB to fail")
	}

	db := &database.DB{}
	if err := db.WithTenantTx(context.Background(), database.TenantContext{}, func(context.Context, pgx.Tx) error {
		return nil
	}); err == nil {
		t.Fatal("expected WithTenantTx with missing TenantID to fail closed")
	}

	if err := db.WithTenantTx(context.Background(), database.TenantContext{
		TenantID: "11111111-1111-4111-8111-111111111111",
	}, nil); err == nil {
		t.Fatal("expected WithTenantTx with nil callback to fail")
	}

	if err := nilDB.WithAuthUserTx(context.Background(), "22222222-2222-4222-8222-222222222222", func(context.Context, pgx.Tx) error {
		return nil
	}); err == nil {
		t.Fatal("expected WithAuthUserTx on nil DB to fail")
	}

	if err := db.WithAuthUserTx(context.Background(), "bad-user", func(context.Context, pgx.Tx) error {
		return nil
	}); err == nil {
		t.Fatal("expected WithAuthUserTx with invalid userID to fail")
	}

	if err := db.WithAuthUserTx(context.Background(), "22222222-2222-4222-8222-222222222222", nil); err == nil {
		t.Fatal("expected WithAuthUserTx with nil callback to fail")
	}
}
