package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/handlers"
	"github.com/su10/hubtender/backend/internal/middleware"
	"github.com/su10/hubtender/backend/internal/repository"
)

// fakeUserAdmin считает обращения к сервису: при отказе по роли их быть не должно.
type fakeUserAdmin struct{ calls int }

func (f *fakeUserAdmin) ListTendersForUserAccess(context.Context) ([]repository.TenderForAccessRow, error) {
	f.calls++
	return nil, nil
}
func (f *fakeUserAdmin) ListAccessUsers(context.Context) ([]repository.AccessUserRow, error) {
	f.calls++
	return nil, nil
}
func (f *fakeUserAdmin) SetTenderExtensionForUsers(context.Context, string, []string, string) error {
	f.calls++
	return nil
}
func (f *fakeUserAdmin) ListPendingUsers(context.Context) ([]repository.PendingUserRow, error) {
	f.calls++
	return nil, nil
}
func (f *fakeUserAdmin) ListAllUsers(context.Context) ([]repository.AdminUserRow, error) {
	f.calls++
	return nil, nil
}
func (f *fakeUserAdmin) ApproveUser(context.Context, string, repository.ApproveInput) error {
	f.calls++
	return nil
}
func (f *fakeUserAdmin) DeleteUser(context.Context, string) error {
	f.calls++
	return nil
}
func (f *fakeUserAdmin) SetUserAccessEnabled(context.Context, string, bool) error {
	f.calls++
	return nil
}
func (f *fakeUserAdmin) UpdateUserProfile(context.Context, string, repository.UpdateUserProfileInput) error {
	f.calls++
	return nil
}
func (f *fakeUserAdmin) SyncUsersAllowedPagesByRole(context.Context, string, []string) error {
	f.calls++
	return nil
}
func (f *fakeUserAdmin) CountUsersWithRole(context.Context, string) (int, error) {
	f.calls++
	return 0, nil
}
func (f *fakeUserAdmin) ListRoles(context.Context) ([]repository.AdminRoleRow, error) {
	f.calls++
	return nil, nil
}
func (f *fakeUserAdmin) FindRoleByCode(context.Context, string) (*repository.AdminRoleRow, error) {
	f.calls++
	return nil, nil
}
func (f *fakeUserAdmin) FindRoleByName(context.Context, string) (*repository.AdminRoleRow, error) {
	f.calls++
	return nil, nil
}
func (f *fakeUserAdmin) CreateRole(context.Context, repository.RoleInput) (*repository.AdminRoleRow, error) {
	f.calls++
	return &repository.AdminRoleRow{}, nil
}
func (f *fakeUserAdmin) UpdateRoleAllowedPages(context.Context, string, []string) error {
	f.calls++
	return nil
}
func (f *fakeUserAdmin) DeleteRole(context.Context, string) error {
	f.calls++
	return nil
}

// userAdminRouter — маршруты управления пользователями; user == nil — без входа.
func userAdminRouter(svc *fakeUserAdmin, user *middleware.AuthUser) *chi.Mux {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if user != nil {
				req = req.WithContext(context.WithValue(req.Context(), middleware.CtxUser, user))
			}
			next.ServeHTTP(w, req)
		})
	})
	registerUserAdminRoutes(r, handlers.NewUserAdminHandler(svc))
	return r
}

// userAdminCases — все маршруты группы; query и body проходят проверки хендлера.
var userAdminCases = []struct {
	method, pattern, query, body string
}{
	{method: "GET", pattern: "/api/v1/admin/tenders-for-access"},
	{method: "GET", pattern: "/api/v1/admin/access-users"},
	{method: "POST", pattern: "/api/v1/admin/tender-extensions", body: `{"tender_id":"t","user_ids":["u"]}`},
	{method: "GET", pattern: "/api/v1/admin/users/pending"},
	{method: "GET", pattern: "/api/v1/admin/users"},
	{method: "GET", pattern: "/api/v1/admin/users/count-by-role", query: "?role_code=engineer"},
	{method: "POST", pattern: "/api/v1/admin/users/{id}/approve", body: `{"role_code":"engineer"}`},
	{method: "DELETE", pattern: "/api/v1/admin/users/{id}"},
	{method: "PATCH", pattern: "/api/v1/admin/users/{id}/access", body: `{"enabled":true}`},
	{method: "PATCH", pattern: "/api/v1/admin/users/{id}", body: `{}`},
	{method: "PATCH", pattern: "/api/v1/admin/users/by-role/{code}/allowed-pages", body: `{"allowed_pages":[]}`},
	{method: "GET", pattern: "/api/v1/admin/roles"},
	{method: "GET", pattern: "/api/v1/admin/roles/by-code", query: "?code=engineer"},
	{method: "GET", pattern: "/api/v1/admin/roles/by-name", query: "?name=engineer"},
	{method: "POST", pattern: "/api/v1/admin/roles", body: `{"code":"c","name":"n"}`},
	{method: "PATCH", pattern: "/api/v1/admin/roles/{code}/allowed-pages", body: `{"allowed_pages":[]}`},
	{method: "DELETE", pattern: "/api/v1/admin/roles/{code}"},
}

func TestUserAdminRoutesRoleGate(t *testing.T) {
	denied := []string{"engineer", "senior_group", "veduschiy_inzhener", "general_director", ""}
	allowed := []string{"administrator", "developer", "director"}
	params := strings.NewReplacer("{id}", regID, "{code}", "engineer")

	for _, c := range userAdminCases {
		t.Run(c.method+" "+c.pattern, func(t *testing.T) {
			call := func(user *middleware.AuthUser) (int, int) {
				svc := &fakeUserAdmin{}
				req := httptest.NewRequest(c.method, params.Replace(c.pattern)+c.query, strings.NewReader(c.body))
				w := httptest.NewRecorder()
				userAdminRouter(svc, user).ServeHTTP(w, req)
				return w.Code, svc.calls
			}

			if code, calls := call(nil); code != http.StatusUnauthorized || calls != 0 {
				t.Errorf("без пользователя: статус %d, вызовов %d, ожидалось 401 и 0", code, calls)
			}
			for _, role := range denied {
				if code, calls := call(&middleware.AuthUser{ID: "u", Role: role}); code != http.StatusForbidden || calls != 0 {
					t.Errorf("роль %q: статус %d, вызовов %d, ожидалось 403 и 0", role, code, calls)
				}
			}
			for _, role := range allowed {
				// 2xx и ровно один вызов: запрос действительно дошёл до сервиса.
				if code, calls := call(&middleware.AuthUser{ID: "u", Role: role}); code < 200 || code >= 300 || calls != 1 {
					t.Errorf("роль %q: статус %d, вызовов %d, ожидалось 2xx и 1", role, code, calls)
				}
			}
		})
	}
}

// Новый маршрут в группе обязан попасть в таблицу проверки доступа.
func TestUserAdminRoutesAllCovered(t *testing.T) {
	var registered, listed []string
	err := chi.Walk(userAdminRouter(&fakeUserAdmin{}, nil),
		func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			registered = append(registered, method+" "+route)
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range userAdminCases {
		listed = append(listed, c.method+" "+c.pattern)
	}
	sort.Strings(registered)
	sort.Strings(listed)
	if got, want := strings.Join(registered, "\n"), strings.Join(listed, "\n"); got != want {
		t.Fatalf("зарегистрированы:\n%s\nв таблице:\n%s", got, want)
	}
}
