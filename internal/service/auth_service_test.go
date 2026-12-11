package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dropzone/internal/model"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const testSecret = "secret-de-test"

// ---------------------------------------------------------------------
// Faux repository : stocke les utilisateurs en mémoire (pas de base de données).
// Il satisfait repository.UserRepository, donc AuthService ne voit pas la différence.
// ---------------------------------------------------------------------

type fakeUserRepo struct {
	users  map[string]*model.User // clé = email
	nextID int64
	err    error // si non nil, toutes les méthodes renvoient cette erreur (simule une panne de la base)
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{users: map[string]*model.User{}}
}

func (f *fakeUserRepo) Create(ctx context.Context, user *model.User) (*model.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	if _, exists := f.users[user.Email]; exists {
		return nil, model.ErrEmailTaken // comme le code 23505 de Postgres
	}
	f.nextID++
	user.ID = f.nextID
	user.CreatedAt = time.Now()
	stored := *user // copie, pour que le test ne modifie pas le "stockage" par erreur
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
	if f.err != nil {
		return nil, f.err
	}
	for _, u := range f.users {
		if u.ID == id {
			cp := *u
			return &cp, nil
		}
	}
	return nil, model.ErrNotFound
}

// signToken fabrique un jeton "à la main" pour tester ParseToken.
func signToken(t *testing.T, method jwt.SigningMethod, key any, claims Claims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("signature du jeton de test impossible : %v", err)
	}
	return s
}

// ---------------------------------------------------------------------
// Register
// ---------------------------------------------------------------------

func TestRegister(t *testing.T) {
	errDB := errors.New("panne base de données")

	tests := []struct {
		name      string
		setup     func(repo *fakeUserRepo) // préparation avant l'appel (optionnel)
		email     string
		password  string
		role      model.Role
		wantErr   error
		wantEmail string // email attendu en base (si succès)
	}{
		{name: "buyer valide", email: "alice@test.com", password: "secret123", role: model.RoleBuyer, wantEmail: "alice@test.com"},
		{name: "seller valide", email: "bob@test.com", password: "secret123", role: model.RoleSeller, wantEmail: "bob@test.com"},
		{name: "email normalisé (espaces + majuscules)", email: "  Alice@TEST.com ", password: "secret123", role: model.RoleBuyer, wantEmail: "alice@test.com"},
		{name: "mot de passe 6 caractères (minimum)", email: "a@test.com", password: "123456", role: model.RoleBuyer, wantEmail: "a@test.com"},
		{name: "mot de passe 72 octets (maximum)", email: "a@test.com", password: strings.Repeat("a", 72), role: model.RoleBuyer, wantEmail: "a@test.com"},

		{name: "email vide", email: "", password: "secret123", role: model.RoleBuyer, wantErr: model.ErrInvalidInput},
		{name: "email seulement des espaces", email: "   ", password: "secret123", role: model.RoleBuyer, wantErr: model.ErrInvalidInput},
		{name: "email sans @", email: "pas-un-email", password: "secret123", role: model.RoleBuyer, wantErr: model.ErrInvalidInput},
		{name: "email au format 'nom <adresse>'", email: "bob <bob@x.com>", password: "secret123", role: model.RoleBuyer, wantErr: model.ErrInvalidInput},
		{name: "mot de passe 5 caractères", email: "a@test.com", password: "12345", role: model.RoleBuyer, wantErr: model.ErrInvalidInput},
		{name: "mot de passe 73 octets", email: "a@test.com", password: strings.Repeat("a", 73), role: model.RoleBuyer, wantErr: model.ErrInvalidInput},
		{name: "rôle inconnu", email: "a@test.com", password: "secret123", role: "admin", wantErr: model.ErrInvalidInput},
		{name: "rôle vide", email: "a@test.com", password: "secret123", role: "", wantErr: model.ErrInvalidInput},
		{
			name:     "email déjà utilisé",
			setup:    func(repo *fakeUserRepo) { repo.users["alice@test.com"] = &model.User{ID: 1, Email: "alice@test.com"} },
			email:    "alice@test.com",
			password: "secret123",
			role:     model.RoleBuyer,
			wantErr:  model.ErrEmailTaken,
		},
		{
			name:     "panne de la base remontée telle quelle",
			setup:    func(repo *fakeUserRepo) { repo.err = errDB },
			email:    "alice@test.com",
			password: "secret123",
			role:     model.RoleBuyer,
			wantErr:  errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeUserRepo()
			if tt.setup != nil {
				tt.setup(repo)
			}
			svc := NewAuthService(repo, testSecret)

			user, err := svc.Register(context.Background(), tt.email, tt.password, tt.role)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("erreur = %v, attendu %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("erreur inattendue : %v", err)
			}
			if user.ID == 0 {
				t.Error("l'utilisateur n'a pas reçu d'ID")
			}
			if user.Email != tt.wantEmail {
				t.Errorf("email = %q, attendu %q", user.Email, tt.wantEmail)
			}
			if user.Role != tt.role {
				t.Errorf("rôle = %q, attendu %q", user.Role, tt.role)
			}
			// le mot de passe ne doit JAMAIS être stocké en clair
			if user.PasswordHash == tt.password {
				t.Fatal("le mot de passe est stocké en clair !")
			}
			if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(tt.password)); err != nil {
				t.Errorf("le hash ne correspond pas au mot de passe : %v", err)
			}
		})
	}
}

// ---------------------------------------------------------------------
// Login
// ---------------------------------------------------------------------

func TestLogin(t *testing.T) {
	errDB := errors.New("panne base de données")

	tests := []struct {
		name     string
		email    string
		password string
		dbDown   bool // simule une panne de la base au moment du login
		wantErr  error
	}{
		{name: "identifiants valides", email: "alice@test.com", password: "secret123"},
		{name: "email en majuscules et espaces", email: "  ALICE@test.com ", password: "secret123"},
		{name: "mauvais mot de passe", email: "alice@test.com", password: "mauvais", wantErr: model.ErrInvalidCredentials},
		{name: "email inconnu", email: "inconnu@test.com", password: "secret123", wantErr: model.ErrInvalidCredentials},
		{name: "email vide", email: "", password: "secret123", wantErr: model.ErrInvalidInput},
		{name: "mot de passe vide", email: "alice@test.com", password: "", wantErr: model.ErrInvalidInput},
		{name: "panne de la base (pas confondue avec mauvais identifiants)", email: "alice@test.com", password: "secret123", dbDown: true, wantErr: errDB},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeUserRepo()
			svc := NewAuthService(repo, testSecret)

			// un utilisateur existant pour chaque cas
			registered, err := svc.Register(context.Background(), "alice@test.com", "secret123", model.RoleSeller)
			if err != nil {
				t.Fatalf("préparation : %v", err)
			}
			if tt.dbDown {
				repo.err = errDB
			}

			token, err := svc.Login(context.Background(), tt.email, tt.password)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("erreur = %v, attendu %v", err, tt.wantErr)
				}
				if token != "" {
					t.Error("aucun jeton ne doit être renvoyé en cas d'erreur")
				}
				return
			}
			if err != nil {
				t.Fatalf("erreur inattendue : %v", err)
			}

			// le jeton doit être relisible et contenir les bonnes infos
			claims, err := svc.ParseToken(token)
			if err != nil {
				t.Fatalf("le jeton renvoyé par Login est refusé par ParseToken : %v", err)
			}
			if claims.UserID != registered.ID {
				t.Errorf("UserID = %d, attendu %d", claims.UserID, registered.ID)
			}
			if claims.Role != model.RoleSeller {
				t.Errorf("Role = %q, attendu %q", claims.Role, model.RoleSeller)
			}
			if claims.ExpiresAt == nil || time.Until(claims.ExpiresAt.Time) < 23*time.Hour {
				t.Errorf("expiration attendue ~24h, obtenu %v", claims.ExpiresAt)
			}
		})
	}
}

// ---------------------------------------------------------------------
// ParseToken
// ---------------------------------------------------------------------

func TestParseToken(t *testing.T) {
	svc := NewAuthService(newFakeUserRepo(), testSecret)

	now := time.Now()
	valid := Claims{
		UserID: 42,
		Role:   model.RoleBuyer,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}
	expired := valid
	expired.RegisteredClaims = jwt.RegisteredClaims{
		IssuedAt:  jwt.NewNumericDate(now.Add(-2 * time.Hour)),
		ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour)),
	}

	tests := []struct {
		name   string
		token  string
		wantOK bool
	}{
		{name: "jeton valide", token: signToken(t, jwt.SigningMethodHS256, []byte(testSecret), valid), wantOK: true},
		{name: "jeton expiré", token: signToken(t, jwt.SigningMethodHS256, []byte(testSecret), expired)},
		{name: "signé avec une autre clé", token: signToken(t, jwt.SigningMethodHS256, []byte("autre-cle"), valid)},
		{name: "algorithme 'none' (non signé)", token: signToken(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid)},
		{name: "autre algorithme (HS512) même avec la bonne clé", token: signToken(t, jwt.SigningMethodHS512, []byte(testSecret), valid)},
		{name: "chaîne quelconque", token: "pas.un.jeton"},
		{name: "chaîne vide", token: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims, err := svc.ParseToken(tt.token)

			if !tt.wantOK {
				if !errors.Is(err, model.ErrInvalidCredentials) {
					t.Fatalf("erreur = %v, attendu %v", err, model.ErrInvalidCredentials)
				}
				return
			}
			if err != nil {
				t.Fatalf("erreur inattendue : %v", err)
			}
			if claims.UserID != 42 || claims.Role != model.RoleBuyer {
				t.Errorf("claims = {UserID:%d Role:%q}, attendu {42 buyer}", claims.UserID, claims.Role)
			}
		})
	}
}
