# Database Migrations (`services/api/migrations`)

Versioned SQL schema migrations for PostgreSQL 18 managed with **Goose** (`github.com/pressly/goose/v3`, pinned at **`v3.24.1`**).

> **Milestone Note:** No business schema tables exist yet. Tenant, store, domain, identity, and commerce schemas will be introduced incrementally in subsequent milestones. Do not create artificial placeholder tables here. Note that running `goose ... status` while no `.sql` migration files exist yet will report `no migration files found`.

## Migration Tooling

Migrations use plain **SQL files** (never Go migration functions) executed explicitly via Goose `v3.24.1`.

- **Never auto-run migrations on API startup.** Schema changes are explicit operational steps.
- **Never edit or delete an already applied migration.** Always create a new forward corrective migration instead.
- **Use transactions by default.** Goose wraps each SQL migration in a PostgreSQL transaction unless `-- +goose NO TRANSACTION` is explicitly required (for example, `CREATE INDEX CONCURRENTLY`).
- **Document non-reversible migrations.** If a `Down` migration cannot safely restore prior state (for example, destructive data drops or irreversible backfills), state that explicitly in the migration header and either keep `-- +goose Down` safe or document a recovery plan.

## Naming Conventions

Use sequential 5-digit version prefixes with descriptive snake_case names:

```text
00001_create_tenants_and_stores.sql
00002_add_store_domains.sql
```

Generate a new sequential SQL migration file using Goose:

```powershell
# From services/api/
go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 -dir migrations create <migration_name> sql -s
```

(`-s` uses sequential numbering `00001_...` instead of timestamps.)

## SQL File Format (`Up` and `Down`)

Every SQL migration file must define both `-- +goose Up` and `-- +goose Down` sections:

```sql
-- +goose Up
-- +goose StatementBegin
CREATE TABLE example_items (
    id UUID PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS example_items;
-- +goose StatementEnd
```

Use `-- +goose StatementBegin` and `-- +goose StatementEnd` around multi-statement blocks, PL/pgSQL functions, or RLS policies containing internal semicolons.

## Reproducible Commands (Windows PowerShell)

Set `DATABASE_URL` (or `TEST_DATABASE_URL` when targeting the test database) in your PowerShell session first:

```powershell
$env:DATABASE_URL = "postgres://arbah_dev_user:changeme-local-dev-only@127.0.0.1:5432/arbah_dev?sslmode=disable"
```

From `services/api/`:

### Inspect migration status (`status`)

```powershell
go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 -dir migrations postgres $env:DATABASE_URL status
```

### Apply pending migrations (`up`)

```powershell
go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 -dir migrations postgres $env:DATABASE_URL up
```

### Roll back the latest migration (`down`)

> **Warning:** Only run `down` intentionally after verifying data impact. In shared or production environments, prefer a new forward corrective migration.

```powershell
go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 -dir migrations postgres $env:DATABASE_URL down
```

### Optional: Install the pinned CLI binary locally

```powershell
go install github.com/pressly/goose/v3/cmd/goose@v3.24.1
goose -dir migrations postgres $env:DATABASE_URL status
```
