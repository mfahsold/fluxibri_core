// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

import (
	"context"
	"errors"
	"testing"

	json "github.com/goccy/go-json"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	"github.com/gomodule/redigo/redis"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

type mockConn struct {
	cmd   string
	args  []interface{}
	reply interface{}
	err   error
}

func (m *mockConn) Do(cmd string, args ...interface{}) (interface{}, error) {
	if cmd != "" {
		m.cmd = cmd
		m.args = args
	}
	if m.err != nil {
		return nil, m.err
	}
	if m.reply == nil {
		m.reply = []interface{}{int64(0)}
	}
	return m.reply, nil
}
func (m *mockConn) Close() error                      { return nil }
func (m *mockConn) Err() error                        { return m.err }
func (m *mockConn) Send(string, ...interface{}) error { return nil }
func (m *mockConn) Flush() error                      { return nil }
func (m *mockConn) Receive() (interface{}, error)     { return nil, nil }

func newTestService(reply interface{}, err error) (*Service, *mockConn) {
	mc := &mockConn{reply: reply, err: err}
	pool := &redis.Pool{Dial: func() (redis.Conn, error) { return mc, nil }}
	client := redisearch.NewClientFromPool(pool, "idx")
	backend := &redisBackend{client: client}
	return &Service{backend: backend}, mc
}

func TestRetrieveDefaultTopK(t *testing.T) {
	svc, conn := newTestService([]interface{}{int64(0)}, nil)
	_, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi"})
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if conn.cmd != "FT.SEARCH" {
		t.Fatalf("unexpected command %s", conn.cmd)
	}
	if len(conn.args) < 5 {
		t.Fatalf("expected args length >=5 got %v", conn.args)
	}
	if conn.args[2] != "LIMIT" || conn.args[3] != 0 || conn.args[4] != 5 {
		t.Fatalf("expected LIMIT 0 5, got %v", conn.args)
	}
}

func TestRetrieveMapsDocuments(t *testing.T) {
	reply := []interface{}{
		int64(1),
		[]byte("d1"),
		[]interface{}{
			[]byte("text"), []byte("hello"),
			[]byte("title"), []byte("doc"),
		},
	}
	svc, _ := newTestService(reply, nil)
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("expected 1 result got %v", resp.GetResults())
	}
	doc := resp.GetResults()[0]
	if doc.GetDocId() != "d1" || doc.GetContent() != "hello" {
		t.Fatalf("unexpected doc %+v", doc)
	}
	var meta map[string]interface{}
	if err := json.Unmarshal([]byte(doc.GetMetadata()), &meta); err != nil {
		t.Fatalf("unmarshal metadata: %v", err)
	}
	if meta["text"] != "hello" || meta["title"] != "doc" {
		t.Fatalf("unexpected metadata %v", meta)
	}
}

func TestRetrieveSearchError(t *testing.T) {
	svc, _ := newTestService(nil, errors.New("boom"))
	_, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	if err == nil {
		t.Fatalf("expected error")
	}
	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.Internal {
		t.Fatalf("expected internal status, got %v", err)
	}
}
