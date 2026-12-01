package gitea_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Mic92/gitea-mq/internal/gitea"
)

// branchServer answers like Forgejo does a user with write access but not
// admin: branch_protections is refused, the branch endpoint carries the rule.
func branchServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/repos/org/app/branch_protections/main", func(w http.ResponseWriter, _ *http.Request) {
		t.Error("branch_protections must not be read: it needs a repository admin")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"user should be an owner or a collaborator with admin write of a repository"}`))
	})
	mux.HandleFunc("GET /api/v1/repos/org/app/branches/main", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":                  "main",
			"protected":             true,
			"enable_status_check":   true,
			"status_check_contexts": []string{"ci / build (*)", "gitea-mq"},
		})
	})
	mux.HandleFunc("GET /api/v1/repos/org/app/branches/gone", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"branch not found"}`, http.StatusNotFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestHTTPClient_GetBranch(t *testing.T) {
	c := gitea.NewHTTPClient(branchServer(t).URL, "token")

	b, err := c.GetBranch(t.Context(), "org", "app", "main")
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || b.Name != "main" || !b.EnableStatusCheck ||
		!slices.Equal(b.StatusCheckContexts, []string{"ci / build (*)", "gitea-mq"}) {
		t.Fatalf("got %+v", b)
	}

	b, err = c.GetBranch(t.Context(), "org", "app", "gone")
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Fatalf("missing branch: got %+v, want nil", b)
	}
}

func TestForge_GetRequiredChecks_WithoutAdmin(t *testing.T) {
	f := gitea.NewForge(gitea.NewHTTPClient(branchServer(t).URL, "token"), "https://gitea.example.com")

	checks, err := f.GetRequiredChecks(t.Context(), "org", "app", "main")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ci / build (*)"}; !slices.Equal(checks, want) {
		t.Fatalf("got %v, want %v", checks, want)
	}
}
