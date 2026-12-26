package mcp

import (
	"context"
	"net/http"
)

type postgresDatabaseInput struct {
	Database string `json:"database" jsonschema:"the database's name"`
}

type postgresPrivilegesInput struct {
	Database string `json:"database" jsonschema:"the database the privileges are in"`
	Role     string `json:"role" jsonschema:"the role holding them"`
}

type postgresQueryInput struct {
	Database string `json:"database" jsonschema:"the database to query"`
	SQL      string `json:"sql" jsonschema:"one SQL statement that only reads"`
}

func registerPostgresTools(t *toolset) {
	registerPostgresReads(t)
	registerPostgresInspection(t)
	registerPostgresDatabaseChanges(t)
	registerPostgresRoleChanges(t)
	registerPostgresRemovals(t)
}

func registerPostgresReads(t *toolset) {
	add(t, tool[noInput]{
		name:        "postgres_list_databases",
		title:       "List PostgreSQL databases",
		description: "Lists every PostgreSQL database with its owner and size.",
		effect:      reads,
		run: func(ctx context.Context, _ noInput) (any, error) {
			return t.api.get(ctx, "/api/postgres/databases")
		},
	})
	add(t, tool[noInput]{
		name:        "postgres_list_roles",
		title:       "List PostgreSQL roles",
		description: "Lists every PostgreSQL role and what it may do server-wide.",
		effect:      reads,
		run: func(ctx context.Context, _ noInput) (any, error) {
			return t.api.get(ctx, "/api/postgres/roles")
		},
	})
	add(t, tool[postgresDatabaseInput]{
		name:        "postgres_list_extensions",
		title:       "List PostgreSQL extensions",
		description: "Lists the extensions installed in one database.",
		effect:      reads,
		target:      func(in postgresDatabaseInput) string { return in.Database },
		run: func(ctx context.Context, in postgresDatabaseInput) (any, error) {
			return t.api.get(ctx, "/api/postgres/databases/{database}/extensions", in.Database)
		},
	})
	add(t, tool[postgresDatabaseInput]{
		name:        "postgres_list_tables",
		title:       "List PostgreSQL tables",
		description: "Lists the tables and views in one database, with their columns.",
		effect:      reads,
		target:      func(in postgresDatabaseInput) string { return in.Database },
		run: func(ctx context.Context, in postgresDatabaseInput) (any, error) {
			return t.api.get(ctx, "/api/postgres/databases/{database}/tables", in.Database)
		},
	})
}

func registerPostgresInspection(t *toolset) {
	add(t, tool[postgresPrivilegesInput]{
		name:        "postgres_get_privileges",
		title:       "Read a PostgreSQL role's privileges",
		description: "Reports what one role may do in one database, by grant and in effect.",
		effect:      reads,
		target:      func(in postgresPrivilegesInput) string { return named(in.Database, in.Role) },
		run: func(ctx context.Context, in postgresPrivilegesInput) (any, error) {
			return t.api.get(ctx, "/api/postgres/databases/{database}/roles/{role}/privileges", in.Database, in.Role)
		},
	})
	add(t, tool[postgresQueryInput]{
		name:  "postgres_query",
		title: "Query a PostgreSQL database",
		description: "Runs one SELECT or other reading statement and returns up to 200 rows. " +
			"The transaction is read-only, so INSERT, UPDATE, DELETE and DDL are refused.",
		// Not marked as reading. The transaction is read-only and the role is a
		// superuser, and a superuser in a read-only transaction can still run
		// COPY ... TO PROGRAM. A client should ask before each one.
		effect: destroys,
		target: func(in postgresQueryInput) string { return in.Database },
		run: func(ctx context.Context, in postgresQueryInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost,
				route:  "/api/postgres/databases/{database}/query",
				args:   []string{in.Database},
				body:   map[string]any{"sql": in.SQL},
			})
		},
	})
}
