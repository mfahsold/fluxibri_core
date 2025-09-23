// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package guestbook

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/valyala/fasthttp"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Entry struct {
	ID        interface{} `bson:"_id,omitempty"`
	Guestbook string      `bson:"guestbook"`
	X         int         `bson:"x"`
	Y         int         `bson:"y"`
	Content   string      `bson:"content"`
	Removed   bool        `bson:"removed"`
	CreatedAt time.Time   `bson:"created_at"`
}

type EntryStore interface {
	Exists(ctx context.Context, guestbook string, x, y int) (bool, error)
	Insert(ctx context.Context, e *Entry) error
}

type MongoStore struct {
	Coll *mongo.Collection
}

func NewMongoStore(coll *mongo.Collection) (*MongoStore, error) {
	s := &MongoStore{Coll: coll}
	if err := s.EnsureIndexes(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *MongoStore) EnsureIndexes(ctx context.Context) error {
	idx := mongo.IndexModel{
		Keys:    bson.D{{Key: "guestbook", Value: 1}, {Key: "x", Value: 1}, {Key: "y", Value: 1}, {Key: "removed", Value: 1}},
		Options: options.Index().SetUnique(true),
	}
	_, err := s.Coll.Indexes().CreateOne(ctx, idx)
	if err != nil && !mongo.IsDuplicateKeyError(err) {
		return err
	}
	return nil
}

func (s *MongoStore) Exists(ctx context.Context, gb string, x, y int) (bool, error) {
	filter := bson.M{"guestbook": gb, "x": x, "y": y, "removed": false}
	err := s.Coll.FindOne(ctx, filter).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

func (s *MongoStore) Insert(ctx context.Context, e *Entry) error {
	e.CreatedAt = time.Now()
	_, err := s.Coll.InsertOne(ctx, e)
	return err
}

// MemoryStore is an in-memory implementation used for tests.
type MemoryStore struct {
	entries map[string]Entry
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{entries: make(map[string]Entry)}
}

func key(gb string, x, y int) string {
	return strings.Join([]string{gb, strconv.Itoa(x), strconv.Itoa(y)}, ":")
}

func (m *MemoryStore) Exists(ctx context.Context, gb string, x, y int) (bool, error) {
	_, ok := m.entries[key(gb, x, y)]
	return ok, nil
}

func (m *MemoryStore) Insert(ctx context.Context, e *Entry) error {
	k := key(e.Guestbook, e.X, e.Y)
	if _, ok := m.entries[k]; ok {
		return mongo.WriteException{WriteErrors: []mongo.WriteError{{Code: 11000}}}
	}
	m.entries[k] = *e
	return nil
}

// AddEntryHandler returns a fasthttp handler for inserting guestbook entries.
func AddEntryHandler(store EntryStore) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		if !ctx.IsPost() {
			ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
			return
		}
		path := string(ctx.Path())
		parts := strings.Split(path, "/")
		if len(parts) != 4 || parts[1] != "api" || parts[3] != "entry" {
			ctx.Error("not found", fasthttp.StatusNotFound)
			return
		}
		slug := parts[2]
		var req struct {
			X       int    `json:"x"`
			Y       int    `json:"y"`
			Content string `json:"content"`
		}
		if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
			ctx.Error("bad request", fasthttp.StatusBadRequest)
			return
		}
		exists, err := store.Exists(ctx, slug, req.X, req.Y)
		if err != nil {
			ctx.Error("internal error", fasthttp.StatusInternalServerError)
			return
		}
		if exists {
			ctx.Error("duplicate", fasthttp.StatusConflict)
			return
		}
		entry := &Entry{Guestbook: slug, X: req.X, Y: req.Y, Content: req.Content}
		if err := store.Insert(ctx, entry); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				ctx.Error("duplicate", fasthttp.StatusConflict)
				return
			}
			ctx.Error("internal error", fasthttp.StatusInternalServerError)
			return
		}
		ctx.SetStatusCode(fasthttp.StatusCreated)
	}
}
