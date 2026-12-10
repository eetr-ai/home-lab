"use server";

import { revalidatePath } from "next/cache";
import * as postgres from "@/lib/api/postgres";
import { withRead, withWrite } from "./_auth";
import type { ActionResult } from "@/lib/api/result";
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
} from "@/lib/api/types";

/**
 * The PostgreSQL section's actions. Each authorizes and then delegates — no
 * business logic here, and none in the pages either: it lives in the API, where
 * the agent reaches it too.
 *
 * Mutations revalidate the section rather than one page. Creating a role changes
 * what the databases tab can show as an owner, and dropping a database changes
 * which extensions can be listed, so refreshing only the page that acted would
 * leave a sibling tab stale.
 */
const SECTION = "/postgres";

export async function readServer(): Promise<ActionResult<DatabaseServer>> {
	return withRead(() => postgres.readServer());
}

export async function listDatabases(): Promise<ActionResult<PostgresDatabase[]>> {
	return withRead(() => postgres.listDatabases());
}

export async function createDatabase(
	request: CreatePostgresDatabase,
): Promise<ActionResult<PostgresDatabase>> {
	return withWrite(async () => {
		const result = await postgres.createDatabase(request);
		if (result.ok) revalidatePath(SECTION, "layout");
		return result;
	});
}

export async function dropDatabase(name: string): Promise<ActionResult<void>> {
	return withWrite(async () => {
		const result = await postgres.dropDatabase(name);
		if (result.ok) revalidatePath(SECTION, "layout");
		return result;
	});
}

export async function listRoles(): Promise<ActionResult<PostgresRole[]>> {
	return withRead(() => postgres.listRoles());
}

export async function createRole(
	request: CreatePostgresRole,
): Promise<ActionResult<PostgresRole>> {
	return withWrite(async () => {
		const result = await postgres.createRole(request);
		if (result.ok) revalidatePath(SECTION, "layout");
		return result;
	});
}

export async function dropRole(name: string): Promise<ActionResult<void>> {
	return withWrite(async () => {
		const result = await postgres.dropRole(name);
		if (result.ok) revalidatePath(SECTION, "layout");
		return result;
	});
}

export async function listExtensions(
	database: string,
): Promise<ActionResult<PostgresExtension[]>> {
	return withRead(() => postgres.listExtensions(database));
}

export async function installExtension(
	database: string,
	name: string,
): Promise<ActionResult<PostgresExtension>> {
	return withWrite(async () => {
		const result = await postgres.installExtension(database, name);
		if (result.ok) revalidatePath(SECTION, "layout");
		return result;
	});
}

export async function updateRole(
	name: string,
	request: UpdatePostgresRole,
): Promise<ActionResult<PostgresRole>> {
	const result = await withWrite(() => postgres.updateRole(name, request));
	if (result.ok) revalidatePath("/postgres", "layout");
	return result;
}

export async function updateDatabase(
	name: string,
	request: UpdatePostgresDatabase,
): Promise<ActionResult<void>> {
	const result = await withWrite(() => postgres.updateDatabase(name, request));
	if (result.ok) revalidatePath("/postgres", "layout");
	return result;
}

/**
 * Run a read-only statement.
 *
 * withRead, not withWrite: this is a read, and the server is what guarantees it —
 * the statement runs in a READ ONLY transaction that is always rolled back.
 * Requiring write access for a SELECT would gate the wrong thing while doing
 * nothing about what it was meant to protect.
 */
export async function runQuery(
	database: string,
	sql: string,
): Promise<ActionResult<QueryResult>> {
	return withRead(() => postgres.runQuery(database, sql));
}

/**
 * Run a statement that commits.
 *
 * withWrite, unlike runQuery: this is the one console path that changes the
 * database, so it is gated by the same write allowlist as creating a role or
 * dropping one. A successful statement can change data or schema, so the section
 * is revalidated — the databases and tables listings may now be different.
 */
export async function executeQuery(
	database: string,
	sql: string,
): Promise<ActionResult<ExecuteResult>> {
	return withWrite(async () => {
		const result = await postgres.executeQuery(database, sql);
		if (result.ok) revalidatePath(SECTION, "layout");
		return result;
	});
}

/** The schema tree's tables and views. A read, like listing anything else. */
export async function listTables(
	database: string,
): Promise<ActionResult<PostgresRelation[]>> {
	return withRead(() => postgres.listTables(database));
}

/**
 * One page of a table. withRead like runQuery: browsing is a read, and the same
 * READ ONLY transaction on the server is what guarantees it.
 */
export async function browseTable(
	database: string,
	request: BrowseRequest,
): Promise<ActionResult<BrowseResult>> {
	return withRead(() => postgres.browseTable(database, request));
}

/** What one role holds in one database. A read, like listing the roles. */
export async function listRolePrivileges(
	database: string,
	role: string,
): Promise<ActionResult<PostgresRolePrivileges>> {
	return withRead(() => postgres.listRolePrivileges(database, role));
}

/**
 * Grant and revoke. withWrite, like every other change to a role: this is DDL run
 * as the panel's superuser, so it sits behind the same write allowlist as
 * creating or dropping one.
 */
export async function changeRolePrivileges(
	database: string,
	role: string,
	changes: PostgresPrivilegeChange[],
): Promise<ActionResult<ChangePostgresPrivilegesResult>> {
	return withWrite(async () => {
		const result = await postgres.changeRolePrivileges(database, role, changes);
		if (result.ok) revalidatePath(SECTION, "layout");
		return result;
	});
}
