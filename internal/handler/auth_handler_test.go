package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dropzone/internal/model"
	"dropzone/internal/service"
)

// ---------------------------------------------------------------------
// Faux repository en mémoire (même principe que dans service/auth_service_test.go).
// Les tests de handler passent par le VRAI AuthService : on teste donc la chaîne
// HTTP → handler → service, sans base de données.
// ---------------------------------------------------------------------

type fakeUserRepo struct {
	users  map[string]*model.User
	nextID int64
	err    error
}

func (f *fakeUserRepo) Create(ctx context.Context, user *model.User) (*model.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	if _, exists := f.users[user.Email]; exists {
		return nil, model.ErrEmailTaken
	}
	f.nextID++
	user.ID = f.nextID
	user.CreatedAt = time.Now()
	stored := *user
	f.users[user.Email] = &stored
	return user, nil
}

func (f *fakeUserRepo) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	u, ok := f.users[email]
	if !ok {
		return nil, model.ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (f *fakeUserRepo) GetByID(ctx context.Context, id int64) (*model.User, error) {
	return nil, model.ErrNotFound
}

// newTestServer construit le vrai router avec un AuthService branché sur le faux repo.
func newTestServer(t *testing.T) (http.Handler, *fakeUserRepo, *service.AuthService) {
	t.Helper()
	repo := &fakeUserRepo{users: map[string]*model.User{}}
	svc := service.NewAuthService(repo, "secret-de-test")
	return NewRouter(NewAuthHandler(svc), nil, NewOrderHandler(nil), svc), repo, svc
}

// doRequest envoie une requête au router et renvoie la réponse enregistrée.
func doRequest(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// ---------------------------------------------------------------------
// POST /auth/register
// ---------------------------------------------------------------------

func TestRegisterHandler(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(repo *fakeUserRepo, svc *service.AuthService)
		body       string
		wantStatus int
	}{
		{name: "inscription valide", body: `{"email":"alice@test.com","password":"secret123","role":"buyer"}`, wantStatus: http.StatusCreated},
		{name: "JSON illisible", body: `{pas du json`, wantStatus: http.StatusBadRequest},
		{name: "body vide", body: ``, wantStatus: http.StatusBadRequest},
		{name: "rôle inconnu", body: `{"email":"alice@test.com","password":"secret123","role":"admin"}`, wantStatus: http.StatusUnprocessableEntity},
		{name: "mot de passe trop court", body: `{"email":"alice@test.com","password":"123","role":"buyer"}`, wantStatus: http.StatusUnprocessableEntity},
		{name: "email invalide", body: `{"email":"pas-un-email","password":"secret123","role":"buyer"}`, wantStatus: http.StatusUnprocessableEntity},
		{name: "champs manquants", body: `{}`, wantStatus: http.StatusUnprocessableEntity},
		{
			name: "email déjà utilisé",
			setup: func(repo *fakeUserRepo, svc *service.AuthService) {
				_, _ = svc.Register(context.Background(), "alice@test.com", "secret123", model.RoleBuyer)
			},
			body:       `{"email":"alice@test.com","password":"autre123","role":"seller"}`,
			wantStatus: http.StatusConflict,
		},
		{
			name:       "panne de la base",
			setup:      func(repo *fakeUserRepo, svc *service.AuthService) { repo.err = errors.New("connexion SQL perdue") },
			body:       `{"email":"alice@test.com","password":"secret123","role":"buyer"}`,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, svc := newTestServer(t)
			if tt.setup != nil {
				tt.setup(repo, svc)
			}

			rec := doRequest(h, http.MethodPost, "/auth/register", tt.body)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, attendu %d (réponse : %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, attendu application/json", ct)
			}

			body := rec.Body.String()
			// sécurité : jamais de hash, ni de détail technique dans la réponse
			if strings.Contains(strings.ToLower(body), "password") || strings.Contains(body, "$2a$") {
				t.Errorf("la réponse contient le mot de passe ou son hash : %s", body)
			}
			if strings.Contains(body, "SQL") {
				t.Errorf("la réponse révèle une erreur interne : %s", body)
			}

			if tt.wantStatus == http.StatusCreated {
				var user model.User
				if err := json.Unmarshal(rec.Body.Bytes(), &user); err != nil {
					t.Fatalf("réponse JSON illisible : %v", err)
				}
				if user.ID == 0 || user.Email != "alice@test.com" || user.Role != model.RoleBuyer {
					t.Errorf("utilisateur renvoyé = %+v", user)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------
// POST /auth/login
// ---------------------------------------------------------------------

func TestLoginHandler(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		dbDown     bool
		wantStatus int
	}{
		{name: "connexion valide", body: `{"email":"alice@test.com","password":"secret123"}`, wantStatus: http.StatusOK},
		{name: "mauvais mot de passe", body: `{"email":"alice@test.com","password":"mauvais"}`, wantStatus: http.StatusUnauthorized},
		{name: "email inconnu", body: `{"email":"inconnu@test.com","password":"secret123"}`, wantStatus: http.StatusUnauthorized},
		{name: "champs vides", body: `{"email":"","password":""}`, wantStatus: http.StatusUnauthorized},
		{name: "JSON illisible", body: `{pas du json`, wantStatus: http.StatusBadRequest},
		{name: "panne de la base", body: `{"email":"alice@test.com","password":"secret123"}`, dbDown: true, wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, svc := newTestServer(t)
			if _, err := svc.Register(context.Background(), "alice@test.com", "secret123", model.RoleSeller); err != nil {
				t.Fatalf("préparation : %v", err)
			}
			if tt.dbDown {
				repo.err = errors.New("connexion SQL perdue")
			}

			rec := doRequest(h, http.MethodPost, "/auth/login", tt.body)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, attendu %d (réponse : %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}

			if tt.wantStatus == http.StatusOK {
				var resp map[string]string
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
					t.Fatalf("réponse JSON illisible : %v", err)
				}
				claims, err := svc.ParseToken(resp["token"])
				if err != nil {
					t.Fatalf("le jeton renvoyé est invalide : %v", err)
				}
				if claims.Role != model.RoleSeller {
					t.Errorf("rôle dans le jeton = %q, attendu seller", claims.Role)
				}
			}
		})
	}
}

// Le router n'accepte que POST sur les routes d'auth.
func TestAuthRoutesMethodNotAllowed(t *testing.T) {
	h, _, _ := newTestServer(t)
	for _, path := range []string{"/auth/register", "/auth/login"} {
		rec := doRequest(h, http.MethodGet, path, "")
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s : status = %d, attendu 405", path, rec.Code)
		}
	}
}
