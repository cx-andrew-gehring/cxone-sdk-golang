package cxone_test

import (
	"context"
	"io"
	"net/http"
	"sync"
	"testing"
)

func TestScansLatestCompletedFiltersAndFetchesOne(t *testing.T) {
	var mu sync.Mutex
	var seen []map[string]string
	c := newWorkflowClient(t, map[string]http.HandlerFunc{
		"/api/scans": func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			mu.Lock()
			seen = append(seen, map[string]string{
				"project-id": q.Get("project-id"), "statuses": q.Get("statuses"),
				"sort": q.Get("sort"), "branch": q.Get("branch"), "limit": q.Get("limit"), "offset": q.Get("offset"),
			})
			mu.Unlock()
			_, _ = io.WriteString(w, `{"totalCount":2,"scans":[{"id":"s9","status":"Completed","projectId":"p1","branch":"main"}]}`)
		},
	})
	got, err := c.Scans().LatestCompleted(context.Background(), "p1", "main")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID() != "s9" {
		t.Fatalf("got %#v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 1 {
		t.Fatalf("want exactly one request, got %d", len(seen))
	}
	want := map[string]string{"project-id": "p1", "statuses": "Completed", "sort": "-created_at", "branch": "main", "limit": "1", "offset": "0"}
	for k, v := range want {
		if seen[0][k] != v {
			t.Errorf("query %s = %q, want %q", k, seen[0][k], v)
		}
	}
}

func TestScansLatestCompletedOmitsBranchWhenEmpty(t *testing.T) {
	c := newWorkflowClient(t, map[string]http.HandlerFunc{
		"/api/scans": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Has("branch") {
				t.Errorf("branch must be omitted, query = %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"totalCount":1,"scans":[{"id":"s1","status":"Completed","projectId":"p1"}]}`)
		},
	})
	if got, err := c.Scans().LatestCompleted(context.Background(), "p1", ""); err != nil || got == nil {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestScansLatestCompletedNoneIsNilNil(t *testing.T) {
	c := newWorkflowClient(t, map[string]http.HandlerFunc{
		"/api/scans": func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `{"totalCount":0,"scans":[]}`)
		},
	})
	got, err := c.Scans().LatestCompleted(context.Background(), "p1", "main")
	if err != nil || got != nil {
		t.Fatalf("want nil, nil; got %v, %v", got, err)
	}
}

func TestScansLatestCompletedRequiresProjectID(t *testing.T) {
	c := newWorkflowClient(t, nil)
	if _, err := c.Scans().LatestCompleted(context.Background(), "", "main"); err == nil {
		t.Error("empty projectID should error")
	}
}
