package service
import (
	"context"
	"dropzone/internal/model"
	"dropzone/internal/repository"
    "errors"
    "time"
    "github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"net/mail"
	"strings"
)

type AuthService struct {
	repo      repository.UserRepository
	jwtSecret string
}

func NewAuthService(repo repository.UserRepository, jwtSecret string) *AuthService {
	return &AuthService{
		repo:      repo,
		jwtSecret: jwtSecret,
	}
}
type Claims struct {
    UserID int64      `json:"user_id"`  
    Role   model.Role `json:"role"`
    jwt.RegisteredClaims
}

func (s *AuthService) Register(ctx context.Context, email, password string, role model.Role) (*model.User, error) {
email = strings.TrimSpace(strings.ToLower(email))
    if email == "" {
        return nil, model.ErrInvalidInput
    }
     addr, err := mail.ParseAddress(email)
    if err != nil || addr.Address != email {
        return nil, model.ErrInvalidInput
    }
    
    if len(password) < 6 || len(password) > 72 {
        return nil, model.ErrInvalidInput
    }
    if role != model.RoleBuyer && role != model.RoleSeller {
        return nil, model.ErrInvalidInput
    }

    hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
    if err != nil {
        return nil, err
    }

    user := &model.User{
        Email:        email,
        PasswordHash: string(hash),
        Role:         role,
    }

    return s.repo.Create(ctx, user)
}

func (s *AuthService) Login(ctx context.Context, email, password string) (string, error) {
    email = strings.TrimSpace(strings.ToLower(email))
    if email == "" || password == "" {
        return "", model.ErrInvalidInput
    }
    //chercher l'utilisateur par email
    user, err := s.repo.GetByEmail(ctx, email)
    if err != nil {
        // Si l'utilisateur n'est pas trouvé, retourner une erreur d'identifiants invalides pour eviter de révéler si l'email est correct ou non
        if errors.Is(err, model.ErrNotFound) {
            return "", model.ErrInvalidCredentials
        }
        return "", err
    }

    // Vérifier le mot de passe
     if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
                return "", model.ErrInvalidCredentials
        }

    //construire les claims
        now := time.Now()
        claims := Claims{
                UserID: user.ID,
                Role:   user.Role,
                RegisteredClaims: jwt.RegisteredClaims{
                        IssuedAt:  jwt.NewNumericDate(now),                     // iat : date de création
                        ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)), // exp : valable 24 h
                },
        }
        
    //signer et renvoyer le jeton
        token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
        return token.SignedString([]byte(s.jwtSecret))
    }
func (s *AuthService) ParseToken(tokenStr string) (*Claims, error) {
        claims := &Claims{}
        _, err := jwt.ParseWithClaims(tokenStr, claims,
                func(t *jwt.Token) (any, error) {
                        return []byte(s.jwtSecret), nil
                },
                jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
        )
        if err != nil {
                return nil, model.ErrInvalidCredentials
        }
        return claims, nil
}




