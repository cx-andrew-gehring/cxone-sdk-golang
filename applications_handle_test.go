package cxone_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/cx-andrew-gehring/cxone-sdk-golang/models"
)

func appsRoutes(t *testing.T) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"/api/applications": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("offset") != "0" {
				_, _ = io.WriteString(w, `{"applications":[]}`)
				return
			}
			// The server filter is a substring match: "pay" also returns "payments-legacy".
			_, _ = io.WriteString(w, `{"totalCount":2,"applications":[
				{"id":"a2","name":"payments-legacy","projectIds":["p9"]},
				{"id":"a1","name":"payments","projectIds":["p1","p2"]}]}`)
		},
		"/api/projects/": func(w http.ResponseWriter, r *http.Request) {
			id := strings.TrimPrefix(r.URL.Path, "/api/projects/")
			if id == "gone" {
				http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
				return
			}
			_, _ = io.WriteString(w, `{"id":"`+id+`","name":"proj-`+id+`","mainBranch":"release","applicationIds":["a1"]}`)
		},
	}
}

func TestApplicationsGetByNameMatchesExactly(t *testing.T) {
	c := newWorkflowClient(t, appsRoutes(t))
	app, err := c.Applications().GetByName(context.Background(), "payments")
	if err != nil || app == nil || app.ID != "a1" {
		t.Fatalf("got %+v, %v", app, err)
	}
	if none, err := c.Applications().GetByName(context.Background(), "pay"); err != nil || none != nil {
		t.Errorf("a substring must not match: %+v, %v", none, err)
	}
	if _, err := c.Applications().GetByName(context.Background(), ""); err == nil {
		t.Error("empty name should error")
	}
}

func TestApplicationsProjectsResolvesInOrderWithPrimaryBranch(t *testing.T) {
	c := newWorkflowClient(t, appsRoutes(t))
	app := &models.Application{ID: "a1", ProjectIDs: []string{"p1", "p2"}}
	got, err := c.Applications().Projects(context.Background(), app)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %d, %v", len(got), err)
	}
	if got[0].ID() != "p1" || got[1].ID() != "p2" || got[0].MainBranch() != "release" {
		t.Errorf("projects = %v %v %q", got[0].ID(), got[1].ID(), got[0].MainBranch())
	}
	empty, err := c.Applications().Projects(context.Background(), &models.Application{})
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("empty application should give an empty slice, got %#v, %v", empty, err)
	}
	if _, err := c.Applications().Projects(context.Background(), &models.Application{ProjectIDs: []string{"p1", "gone"}}); err == nil {
		t.Error("an unloadable project should fail the call")
	}
	if _, err := c.Applications().Projects(context.Background(), nil); err == nil {
		t.Error("nil application should error")
	}
}
