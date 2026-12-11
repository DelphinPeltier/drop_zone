package middleware

import (
        "context"
        "net/http"
        "strings"

        "dropzone/internal/httputil"
        "dropzone/internal/model"
        "dropzone/internal/service"
)

// Type privé : personne en dehors de ce package ne peut créer la même clé,
// donc aucun risque de collision dans le contexte.
type ctxKey struct{}

// TokenParser : tout ce qui sait vérifier un jeton.
// AuthService le satisfait automatiquement grâce à sa méthode ParseToken.
type TokenParser interface {
        ParseToken(token string) (*service.Claims, error)
}

//Le middleware d'authentification (401) :
func RequireAuth(parser TokenParser) func(http.Handler) http.Handler {
        return func(next http.Handler) http.Handler {
                return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                        tokenStr, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
                        if !ok || tokenStr == "" {
                                httputil.WriteError(w, http.StatusUnauthorized, "jeton manquant")
                                return
                        }
                        claims, err := parser.ParseToken(tokenStr)
                        if err != nil {
                                httputil.WriteError(w, http.StatusUnauthorized, "jeton invalide")
                                return
                        }
                        ctx := context.WithValue(r.Context(), ctxKey{}, claims)
                        next.ServeHTTP(w, r.WithContext(ctx))
                })
        }
}

//Le middleware des rôles (403) et le lecteur de contexte :
func RequireRole(role model.Role) func(http.Handler) http.Handler {
        return func(next http.Handler) http.Handler {
                return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                        claims, ok := ClaimsFrom(r.Context())
                        if !ok {
                                httputil.WriteError(w, http.StatusUnauthorized, "non authentifié")
                                return
                        }
                        if claims.Role != role {
                                httputil.WriteError(w, http.StatusForbidden, "rôle insuffisant")
                                return
                        }
                        next.ServeHTTP(w, r)
                })
        }
}

// ClaimsFrom récupère l'utilisateur connecté (à utiliser dans les handlers).
func ClaimsFrom(ctx context.Context) (*service.Claims, bool) {
        claims, ok := ctx.Value(ctxKey{}).(*service.Claims)
        return claims, ok
}