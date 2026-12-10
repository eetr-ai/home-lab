import { call, seg } from "./http";
import type { ActionResult } from "./result";
import type {
	BrowseRequest,
	BrowseResult,
	ChangePostgresPrivilegesResult,
	ExecuteResult,
	CreatePostgresDatabase,
	CreatePostgresRole,
	DatabaseServer,
	PostgresDatabase,
	PostgresExtension,
	PostgresRelation,
	PostgresPrivilegeChange,
	PostgresRole,
	PostgresRolePrivileges,
	QueryResult,
	UpdatePostgresDatabase,
	UpdatePostgresRole,
} from "./types";

/**
 * The PostgreSQL operations, named for what they do rather than for the verb and
 * path that carry them out. Mirrors admin/api/internal/postgres, so the vertical
 * seam runs from the browser to the database.
 */

export function readServer(): Promise<ActionResult<DatabaseServer>> {
	return call<DatabaseServer>("GET", "/api/postgres/server");
}

export function listDatabases(): Promise<ActionResult<PostgresDatabase[]>> {
	return call<PostgresDatabase[]>("GET", "/api/postgres/databases");
}

export function createDatabase(
	request: CreatePostgresDatabase,
): Promise<ActionResult<PostgresDatabase>> {
	return call<PostgresDatabase>("POST", "/api/postgres/databases", request);
}

export function dropDatabase(name: string): Promise<ActionResult<void>> {
	return call<void>("DELETE", `/api/postgres/databases/${seg(name)}`);
}

export function listRoles(): Promise<ActionResult<PostgresRole[]>> {
	return call<PostgresRole[]>("GET", "/api/postgres/roles");
}

export function createRole(request: CreatePostgresRole): Promise<ActionResult<PostgresRole>> {
	return call<PostgresRole>("POST", "/api/postgres/roles", request);
}

export function dropRole(name: string): Promise<ActionResult<void>> {
	return call<void>("DELETE", `/api/postgres/roles/${seg(name)}`);
}

/** Extensions are per-database, so listing them names one. */
export function listExtensions(database: string): Promise<ActionResult<PostgresExtension[]>> {
	return call<PostgresExtension[]>("GET", `/api/postgres/databases/${seg(database)}/extensions`);
}

export function installExtension(
	database: string,
	name: string,
): Promise<ActionResult<PostgresExtension>> {
	return call<PostgresExtension>("POST", `/api/postgres/databases/${seg(database)}/extensions`, {
		name,
	});
}

export function updateRole(
	name: string,
	request: UpdatePostgresRole,
): Promise<ActionResult<PostgresRole>> {
	return call<PostgresRole>("PUT", `/api/postgres/roles/${seg(name)}`, request);
}

export function updateDatabase(
	name: string,
	request: UpdatePostgresDatabase,
): Promise<ActionResult<void>> {
	return call<void>("PUT", `/api/postgres/databases/${seg(name)}`, request);
}

/** POST because the statement goes in the body. It is a read; the server enforces that. */
export function runQuery(database: string, sql: string): Promise<ActionResult<QueryResult>> {
	return call<QueryResult>("POST", `/api/postgres/databases/${seg(database)}/query`, { sql });
}

/** Run a statement that commits. Write access is enforced by the action. */
export function executeQuery(database: string, sql: string): Promise<ActionResult<ExecuteResult>> {
	return call<ExecuteResult>("POST", `/api/postgres/databases/${seg(database)}/execute`, { sql });
}

/** The tables and views in one database, each with its columns, for the schema tree. */
export function listTables(database: string): Promise<ActionResult<PostgresRelation[]>> {
	return call<PostgresRelation[]>("GET", `/api/postgres/databases/${seg(database)}/tables`);
}

/** One keyset-paginated page of a table. POST because the request goes in the body. */
export function browseTable(
	database: string,
	request: BrowseRequest,
): Promise<ActionResult<BrowseResult>> {
	return call<BrowseResult>("POST", `/api/postgres/databases/${seg(database)}/browse`, request);
}

/** What one role holds in one database. Privileges are per database, so this names one. */
export function listRolePrivileges(
	database: string,
	role: string,
): Promise<ActionResult<PostgresRolePrivileges>> {
	return call<PostgresRolePrivileges>(
		"GET",
		`/api/postgres/databases/${seg(database)}/roles/${seg(role)}/privileges`,
	);
}

/** Apply a set of grants and revokes together, in one transaction. */
export function changeRolePrivileges(
	database: string,
	role: string,
	changes: PostgresPrivilegeChange[],
): Promise<ActionResult<ChangePostgresPrivilegesResult>> {
	return call<ChangePostgresPrivilegesResult>(
		"POST",
		`/api/postgres/databases/${seg(database)}/roles/${seg(role)}/privileges`,
		{ changes },
	);
}
