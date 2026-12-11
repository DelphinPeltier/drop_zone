package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"dropzone/internal/model"
	"dropzone/internal/service"
)

// fakeParser remplace AuthService : il renvoie ce qu'on lui dit de renvoyer.
// C'est tout l'intérêt de l'interface TokenParser.
type fakeParser struct {
	claims *service.Claims
	err    error
	gotTok string // le jeton reçu, pour vérifier que "Bearer " a bien été retiré
}

func (f *fakeParser) ParseToken(token string) (*service.Claims, error) {
	f.gotTok = token
	return f.claims, f.err
}

// nextHandler joue le rôle du "vrai" handler : il note s'il a été appelé
// et ce que ClaimsFrom lui renvoie.
type nextHandler struct {
	called bool
	claims *service.Claims
}

func (n *nextHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n.called = true
	n.claims, _ = ClaimsFrom(r.Context())
	w.WriteHeader(http.StatusOK)
}

func TestRequireAuth(t *testing.T) {
	buyer := &service.Claims{UserID: 7, Role: model.RoleBuyer}

	tests := []struct {
		name       string
		header     string // valeur de l'en-tête Authorization ("" = absent)
		parser     *fakeParser
		wantStatus int
		wantCalled bool
	}{
		{name: "jeton valide", header: "Bearer abc.def.ghi", parser: &fakeParser{claims: buyer}, wantStatus: 200, wantCalled: true},
		{name: "en-tête absent", header: "", parser: &fakeParser{claims: buyer}, wantStatus: 401},
		{name: "mauvais schéma (Basic)", header: "Basic dXNlcjpwYXNz", parser: &fakeParser{claims: buyer}, wantStatus: 401},
		{name: "Bearer sans jeton", header: "Bearer ", parser: &fakeParser{claims: buyer}, wantStatus: 401},
		{name: "'bearer' en minuscules", header: "bearer abc", parser: &fakeParser{claims: buyer}, wantStatus: 401},
		{name: "jeton refusé par le parser", header: "Bearer abc", parser: &fakeParser{err: errors.New("invalide")}, wantStatus: 401},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := &nextHandler{}
			h := RequireAuth(tt.parser)(next)

			req := httptest.NewRequest(http.MethodGet, "/protege", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, attendu %d", rec.Code, tt.wantStatus)
			}
			if next.called != tt.wantCalled {
				t.Errorf("handler suivant appelé = %v, attendu %v", next.called, tt.wantCalled)
			}
			if tt.wantCalled {
				if tt.parser.gotTok != "abc.def.ghi" {
					t.Errorf("jeton transmis au parser = %q, attendu %q", tt.parser.gotTok, "abc.def.ghi")
				}
				if next.claims == nil || next.claims.UserID != 7 {
					t.Errorf("ClaimsFrom dans le handler = %+v, attendu UserID 7", next.claims)
				}
			}
		})
	}
}

func TestRequireRole(t *testing.T) {
	tests := []struct {
		name       string
		withAuth   bool // RequireAuth placé avant RequireRole ?
		userRole   model.Role
		required   model.Role
		wantStatus int
		wantCalled bool
	}{
		{name: "seller sur route seller", withAuth: true, userRole: model.RoleSeller, required: model.RoleSeller, wantStatus: 200, wantCalled: true},
		{name: "buyer sur route buyer", withAuth: true, userRole: model.RoleBuyer, required: model.RoleBuyer, wantStatus: 200, wantCalled: true},
		{name: "buyer sur route seller", withAuth: true, userRole: model.RoleBuyer, required: model.RoleSeller, wantStatus: 403},
		{name: "seller sur route buyer", withAuth: true, userRole: model.RoleSeller, required: model.RoleBuyer, wantStatus: 403},
		{name: "RequireRole sans RequireAuth avant", withAuth: false, required: model.RoleSeller, wantStatus: 401},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := &nextHandler{}
			var h http.Handler = RequireRole(tt.required)(next)
			if tt.withAuth {
				parser := &fakeParser{claims: &service.Claims{UserID: 1, Role: tt.userRole}}
				h = RequireAuth(parser)(h) // même emboîtement que dans le router
			}

			req := httptest.NewRequest(http.MethodPost, "/drops", nil)
			req.Header.Set("Authorization", "Bearer abc")
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, attendu %d", rec.Code, tt.wantStatus)
			}
			if next.called != tt.wantCalled {
				t.Errorf("handler suivant appelé = %v, attendu %v", next.called, tt.wantCalled)
			}
		})
	}
}
