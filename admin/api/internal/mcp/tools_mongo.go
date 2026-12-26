package mcp

import (
	"context"
	"net/http"
)

type mongoDatabaseInput struct {
	Database string `json:"database" jsonschema:"the database's name"`
}

type mongoFindInput struct {
	Database   string         `json:"database" jsonschema:"the database to search"`
	Collection string         `json:"collection" jsonschema:"the collection to search"`
	Filter     map[string]any `json:"filter,omitempty" jsonschema:"a MongoDB query document; omit to match everything"`
	Projection map[string]any `json:"projection,omitempty" jsonschema:"which fields to return; omit for whole documents"`
	Sort       map[string]any `json:"sort,omitempty" jsonschema:"the order, such as {\"createdAt\": -1}"`
	Limit      int            `json:"limit,omitempty" jsonschema:"how many documents, 50 by default and at most 200"`
}

func registerMongoTools(t *toolset) {
	registerMongoReads(t)
	registerMongoDatabaseChanges(t)
	registerMongoUserChanges(t)
	registerMongoRemovals(t)
}

func registerMongoReads(t *toolset) {
	add(t, tool[noInput]{
		name:        "mongo_list_databases",
		title:       "List MongoDB databases",
		description: "Lists every MongoDB database with its size.",
		effect:      reads,
		run: func(ctx context.Context, _ noInput) (any, error) {
			return t.api.get(ctx, "/api/mongo/databases")
		},
	})
	add(t, tool[mongoDatabaseInput]{
		name:        "mongo_list_collections",
		title:       "List MongoDB collections",
		description: "Lists the collections and views in one database.",
		effect:      reads,
		target:      func(in mongoDatabaseInput) string { return in.Database },
		run: func(ctx context.Context, in mongoDatabaseInput) (any, error) {
			return t.api.get(ctx, "/api/mongo/databases/{database}/collections", in.Database)
		},
	})
	add(t, tool[mongoDatabaseInput]{
		name:  "mongo_list_users",
		title: "List MongoDB users",
		description: "Lists the users defined in one database and their roles. A MongoDB user belongs to " +
			"the database it was created in and authenticates there.",
		effect: reads,
		target: func(in mongoDatabaseInput) string { return in.Database },
		run: func(ctx context.Context, in mongoDatabaseInput) (any, error) {
			return t.api.get(ctx, "/api/mongo/databases/{database}/users", in.Database)
		},
	})
	add(t, tool[mongoFindInput]{
		name:  "mongo_find",
		title: "Find MongoDB documents",
		description: "Returns documents from one collection. Only a find: aggregation, commands and " +
			"operators that run JavaScript are refused.",
		effect: reads,
		target: func(in mongoFindInput) string { return named(in.Database, in.Collection) },
		run: func(ctx context.Context, in mongoFindInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost,
				route:  "/api/mongo/databases/{database}/find",
				args:   []string{in.Database},
				body: map[string]any{
					"collection": in.Collection, "filter": in.Filter, "projection": in.Projection,
					"sort": in.Sort, "limit": in.Limit,
				},
			})
		},
	})
}
