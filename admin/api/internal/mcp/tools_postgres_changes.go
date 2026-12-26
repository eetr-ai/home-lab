package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

const (
	postgresDatabaseRoute = "/api/postgres/databases/{database}"
	postgresRoleRoute     = "/api/postgres/roles/{role}"
)

type postgresCreateDatabaseInput struct {
	Name  string `json:"name" jsonschema:"the new database's name"`
	Owner string `json:"owner,omitempty" jsonschema:"an existing role to own it; an application's own role is usual"`
}

type postgresOwnerInput struct {
	Database string `json:"database" jsonschema:"the database to change"`
	Owner    string `json:"owner" jsonschema:"the existing role that will own it"`
}

type postgresExtensionInput struct {
	Database  string `json:"database" jsonschema:"the database to install it in"`
	Extension string `json:"extension" jsonschema:"the extension's name, such as vector or pgcrypto"`
}

type postgresCreateRoleInput struct {
	Name              string            `json:"name" jsonschema:"the new role's name"`
	Credential        *credentialSecret `json:"credential,omitempty" jsonschema:"makes it a login; where to save it"`
	Database          string            `json:"database,omitempty" jsonschema:"the name to save under databaseKey"`
	CanCreateDatabase bool              `json:"canCreateDatabase,omitempty" jsonschema:"let the role create databases"`
	CanCreateRole     bool              `json:"canCreateRole,omitempty" jsonschema:"let the role create other roles"`
}

type postgresRotateInput struct {
	Role       string           `json:"role" jsonschema:"the role whose password to replace"`
	Credential credentialSecret `json:"credential" jsonschema:"the Secret to save it to, created if missing"`
	Database   string           `json:"database,omitempty" jsonschema:"the name to save under databaseKey"`
}

// postgresPrivilegeChange is one GRANT or REVOKE, in the API's own terms.
type postgresPrivilegeChange struct {
	Action     string   `json:"action" jsonschema:"grant or revoke"`
	Target     string   `json:"target" jsonschema:"what it applies to; see the tool's description"`
	Schema     string   `json:"schema,omitempty" jsonschema:"the schema, for every target but database"`
	Objects    []string `json:"objects,omitempty" jsonschema:"names, for the table and sequence targets"`
	Privileges []string `json:"privileges" jsonschema:"such as CONNECT, USAGE or SELECT; never ALL"`
	Owner      string   `json:"owner,omitempty" jsonschema:"for the default targets, who creates the objects"`
}

type postgresChangePrivilegesInput struct {
	Database string                    `json:"database" jsonschema:"the database the privileges are in"`
	Role     string                    `json:"role" jsonschema:"the role to change"`
	Changes  []postgresPrivilegeChange `json:"changes" jsonschema:"applied together, or not at all"`
}

type postgresDropDatabaseInput struct {
	Database string `json:"database" jsonschema:"the database to drop"`
	Confirm  string `json:"confirm" jsonschema:"the database's name again, exactly"`
}

type postgresDropRoleInput struct {
	Role    string `json:"role" jsonschema:"the role to drop"`
	Confirm string `json:"confirm" jsonschema:"the role's name again, exactly"`
}

func registerPostgresDatabaseChanges(t *toolset) {
	add(t, tool[postgresCreateDatabaseInput]{
		name:        "postgres_create_database",
		title:       "Create a PostgreSQL database",
		description: "Creates a database. To give an application its own, create its role first and name it as owner.",
		effect:      adds,
		target:      func(in postgresCreateDatabaseInput) string { return in.Name },
		run: func(ctx context.Context, in postgresCreateDatabaseInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost, route: "/api/postgres/databases",
				body: map[string]any{fieldName: in.Name, "owner": in.Owner},
			})
		},
	})
	add(t, tool[postgresOwnerInput]{
		name:        "postgres_set_database_owner",
		title:       "Change a PostgreSQL database's owner",
		description: "Makes an existing role the owner of a database.",
		effect:      adds,
		target:      func(in postgresOwnerInput) string { return named(in.Database, in.Owner) },
		run: func(ctx context.Context, in postgresOwnerInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPut, route: postgresDatabaseRoute, args: []string{in.Database},
				body: map[string]any{"owner": in.Owner},
			})
		},
	})
	add(t, tool[postgresExtensionInput]{
		name:        "postgres_add_extension",
		title:       "Install a PostgreSQL extension",
		description: "Installs an extension in one database.",
		effect:      adds,
		target:      func(in postgresExtensionInput) string { return named(in.Database, in.Extension) },
		run: func(ctx context.Context, in postgresExtensionInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost, route: postgresDatabaseRoute + "/extensions",
				args: []string{in.Database}, body: map[string]any{fieldName: in.Extension},
			})
		},
	})
}

func registerPostgresRoleChanges(t *toolset) {
	add(t, tool[postgresCreateRoleInput]{
		name:  "postgres_create_role",
		title: "Create a PostgreSQL role",
		description: "Creates a role. With credential, the role can log in: a password is generated on the " +
			"server and saved to a new Kubernetes Secret, and only the Secret's name and keys are returned. " +
			"Without it, the role is a group that cannot log in.",
		effect: adds,
		target: func(in postgresCreateRoleInput) string { return in.Name },
		run: func(ctx context.Context, in postgresCreateRoleInput) (any, error) {
			return createPostgresRole(ctx, t.api, in)
		},
	})
	add(t, tool[postgresRotateInput]{
		name:  "postgres_rotate_password",
		title: "Rotate a PostgreSQL role's password",
		description: "Replaces a role's password with a generated one and saves it to a Kubernetes Secret, " +
			"changing only the credential's keys if the Secret exists. The old password stops working at " +
			"once, so whatever reads the Secret has to be restarted or redeployed.",
		effect: destroys,
		target: func(in postgresRotateInput) string { return in.Role },
		run: func(ctx context.Context, in postgresRotateInput) (any, error) {
			return rotatePostgresPassword(ctx, t.api, in)
		},
	})
	add(t, tool[postgresChangePrivilegesInput]{
		name:  "postgres_change_privileges",
		title: "Change a PostgreSQL role's privileges",
		description: "Grants and revokes privileges in one database, in one transaction, and returns the " +
			"statements it ran. A target is database, schema, table, sequence, allTables, allSequences, " +
			"defaultTables or defaultSequences: the all ones cover what exists now, and the default ones what " +
			"owner creates later.",
		effect: adds,
		target: func(in postgresChangePrivilegesInput) string { return named(in.Database, in.Role) },
		run: func(ctx context.Context, in postgresChangePrivilegesInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost, route: postgresDatabaseRoute + "/roles/{role}/privileges",
				args: []string{in.Database, in.Role}, body: map[string]any{"changes": in.Changes},
			})
		},
	})
}

func registerPostgresRemovals(t *toolset) {
	add(t, tool[postgresDropDatabaseInput]{
		name:        "postgres_drop_database",
		title:       "Drop a PostgreSQL database",
		description: "Permanently deletes a database and everything in it. This cannot be undone.",
		effect:      destroys,
		target:      func(in postgresDropDatabaseInput) string { return in.Database },
		confirm:     func(in postgresDropDatabaseInput) (typed, name string) { return in.Confirm, in.Database },
		run: func(ctx context.Context, in postgresDropDatabaseInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodDelete, route: postgresDatabaseRoute, args: []string{in.Database},
			})
		},
	})
	add(t, tool[postgresDropRoleInput]{
		name:  "postgres_drop_role",
		title: "Drop a PostgreSQL role",
		description: "Permanently deletes a role. PostgreSQL refuses while the role still owns something. A " +
			"Secret holding its password is left alone.",
		effect:  destroys,
		target:  func(in postgresDropRoleInput) string { return in.Role },
		confirm: func(in postgresDropRoleInput) (typed, name string) { return in.Confirm, in.Role },
		run: func(ctx context.Context, in postgresDropRoleInput) (any, error) {
			return t.api.send(ctx, request{method: http.MethodDelete, route: postgresRoleRoute, args: []string{in.Role}})
		},
	})
}

func createPostgresRole(ctx context.Context, api *backend, in postgresCreateRoleInput) (any, error) {
	create := func(ctx context.Context, password string) (json.RawMessage, error) {
		return api.send(ctx, request{
			method: http.MethodPost, route: "/api/postgres/roles",
			body: map[string]any{
				fieldName: in.Name, fieldPassword: password, "canLogin": password != "",
				"canCreateDatabase": in.CanCreateDatabase, "canCreateRole": in.CanCreateRole,
			},
		})
	}
	if in.Credential == nil {
		return create(ctx, "")
	}

	who := login{user: in.Name, database: in.Database}
	if err := checkDatabaseKey(*in.Credential, who); err != nil {
		return nil, err
	}
	p, err := planNew(ctx, api, *in.Credential, who)
	if err != nil {
		return nil, err
	}
	return issue(ctx, api, p, create)
}

// rotatePostgresPassword sends the role's current settings back with the new
// password, because the API takes a role's whole state and would otherwise clear
// the ones left out.
func rotatePostgresPassword(ctx context.Context, api *backend, in postgresRotateInput) (any, error) {
	who := login{user: in.Role, database: in.Database}
	if err := checkDatabaseKey(in.Credential, who); err != nil {
		return nil, err
	}
	p, err := planCredential(ctx, api, in.Credential, who)
	if err != nil {
		return nil, err
	}

	// Read last, so that a setting somebody has just changed is not put back.
	raw, err := api.get(ctx, "/api/postgres/roles")
	if err != nil {
		return nil, err
	}
	var roles []struct {
		Name              string `json:"name"`
		CanLogin          bool   `json:"canLogin"`
		CanCreateDatabase bool   `json:"canCreateDatabase"`
		CanCreateRole     bool   `json:"canCreateRole"`
		ConnectionLimit   int    `json:"connectionLimit"`
	}
	if err := json.Unmarshal(raw, &roles); err != nil {
		return nil, fmt.Errorf("read the roles: %w", err)
	}
	for _, role := range roles {
		if role.Name != in.Role {
			continue
		}
		if !role.CanLogin {
			return nil, fmt.Errorf("%s cannot log in, so it has no password to rotate", in.Role)
		}
		return issue(ctx, api, p, func(ctx context.Context, password string) (json.RawMessage, error) {
			return api.send(ctx, request{
				method: http.MethodPut, route: postgresRoleRoute, args: []string{in.Role},
				body: map[string]any{
					"canLogin": true, "canCreateDatabase": role.CanCreateDatabase,
					"canCreateRole": role.CanCreateRole, "connectionLimit": role.ConnectionLimit,
					fieldPassword: password,
				},
			})
		})
	}
	return nil, fmt.Errorf("there is no role named %q", in.Role)
}

// checkDatabaseKey refuses a key with nothing to put in it, before the password
// has changed rather than when the Secret is written.
func checkDatabaseKey(secret credentialSecret, who login) error {
	if secret.DatabaseKey != "" && who.database == "" {
		return fmt.Errorf("credential.databaseKey is %q, but no database was named to save there", secret.DatabaseKey)
	}
	return nil
}
