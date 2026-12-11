# DropZone — Partie Ayman : Authentification & Drops

> Document d'explication de mon travail : **ce que j'ai fait, comment ça marche, et comment l'expliquer**.
> État au 11/12/2026, branche `feature/models-user-drop`.

---

## Sommaire

1. [Vue d'ensemble : l'architecture en couches](#1-vue-densemble--larchitecture-en-couches)
2. [Le parcours d'une requête](#2-le-parcours-dune-requête)
3. [Authentification](#3-authentification)
   - 3.1 User model et erreurs
   - 3.2 UserRepository (Postgres)
   - 3.3 AuthService : Register, Login, ParseToken
   - 3.4 Le JWT expliqué
   - 3.5 Les middlewares (401 / 403)
   - 3.6 AuthHandler (HTTP)
   - 3.7 Router et main.go (injection de dépendances)
4. [Drops](#4-drops)
   - 4.1 Drop model et statut calculé
   - 4.2 DropRepository (interface)
   - 4.3 PostgresDropRepo (SQL)
   - 4.4 DropService (règles métier)
   - 4.5 DropHandler (à faire)
5. [Sécurité : ce que j'ai protégé et pourquoi](#5-sécurité--ce-que-jai-protégé-et-pourquoi)
6. [Git : ce qui s'est passé et ce que j'ai appris](#6-git--ce-qui-sest-passé-et-ce-que-jai-appris)
7. [État des tâches](#7-état-des-tâches)
8. [Questions probables à l'oral et réponses](#8-questions-probables-à-loral-et-réponses)
9. [Glossaire](#9-glossaire)

---

## 1. Vue d'ensemble : l'architecture en couches

Le projet suit l'architecture **handler → service → repository** demandée dans `architecture.md`.

```
          Client (navigateur, curl, Postman)
                        │  requête HTTP
                        ▼
┌──────────────────────────────────────────────────┐
│ middleware   (internal/middleware)               │  "As-tu un jeton ? As-tu le bon rôle ?"
├──────────────────────────────────────────────────┤
│ handler      (internal/handler)                  │  Lit HTTP (JSON, URL) → appelle le service
│                                                  │  → traduit le résultat en code HTTP
├──────────────────────────────────────────────────┤
│ service      (internal/service)                  │  RÈGLES MÉTIER : validation, droits,
│                                                  │  hachage, JWT. Ne connaît ni HTTP ni SQL.
├──────────────────────────────────────────────────┤
│ repository   (internal/repository)               │  SQL uniquement : lire/écrire en base
└──────────────────────────────────────────────────┘
                        │
                        ▼
                    PostgreSQL
```

**Le `model`** (`internal/model`) est partagé par toutes les couches : ce sont les structures de données (`User`, `Drop`) et les erreurs métier (`ErrNotFound`, `ErrForbidden`…).

### Pourquoi séparer en couches ?

| Avantage | Exemple concret dans mon code |
|---|---|
| **Chaque couche a une seule responsabilité** | Le service vérifie « le vendeur est-il propriétaire ? », le repo ne fait que du SQL. |
| **On peut tester sans base de données** | Le service dépend d'une **interface** (`UserRepository`), donc en test on lui donne un faux repo en mémoire. |
| **On peut changer une couche sans toucher les autres** | Si on passe de PostgreSQL à MySQL, seul le repository change. |
| **Les erreurs traversent proprement les couches** | Le repo renvoie `model.ErrNotFound`, le service le laisse passer, le handler le transforme en **404**. |

### Comment les erreurs circulent

C'est un point clé à savoir expliquer : **chaque couche parle sa propre langue**.

```
PostgreSQL :  "no rows in result set"      (sql.ErrNoRows)
     │  le repository traduit
     ▼
Métier     :  model.ErrNotFound
     │  le service laisse passer (ou renvoie ses propres erreurs métier)
     ▼
HTTP       :  404 Not Found  {"message": "drop introuvable"}
     (le handler traduit)
```

Le service ne sait pas ce qu'est un « 404 », et le handler ne sait pas ce qu'est `sql.ErrNoRows`.

---

## 2. Le parcours d'une requête

Exemple : un vendeur crée un drop avec `POST /drops`.

```
1. Client       POST /drops
                Authorization: Bearer eyJhbGciOi...
                {"product":"Air Max","price_cents":15000,"stock":50,"opens_at":"2026-12-20T18:00:00Z"}

2. Router       "POST /drops" → RequireAuth → RequireRole(seller) → DropHandler.Create

3. RequireAuth  lit "Bearer ...", appelle AuthService.ParseToken
                ✗ jeton absent/invalide → 401, STOP
                ✓ range {UserID: 7, Role: seller} dans le contexte de la requête

4. RequireRole  lit les claims dans le contexte
                ✗ rôle ≠ seller → 403, STOP

5. Handler      décode le JSON, récupère UserID=7 depuis le contexte
                appelle DropService.Create(ctx, 7, input)

6. Service      RemainingStock = Stock, SellerID = 7
                valide : produit non vide, prix > 0, stock > 0, ouverture dans le futur
                ✗ invalide → ErrInvalidInput
                appelle DropRepository.Create

7. Repository   INSERT INTO drops (...) VALUES ($1..$7) RETURNING id, created_at

8. Retour       Handler : 201 Created + en-tête Location: /drops/42 + JSON du drop
```

---

## 3. Authentification

### 3.1 User model et erreurs

**Fichiers :** `internal/model/user.go`, `internal/model/errors.go`

```go
type Role string

const (
    RoleBuyer  Role = "buyer"
    RoleSeller Role = "seller"
)

type User struct {
    ID           int64     `json:"id"`
    Email        string    `json:"email"`
    PasswordHash string    `json:"-"`
    Role         Role      `json:"role"`
    CreatedAt    time.Time `json:"created_at"`
}
```

**Ce qu'il faut savoir expliquer :**

- **`type Role string`** : un type dédié plutôt qu'un simple `string`. On ne peut pas mélanger par erreur un rôle avec un email, et les valeurs possibles sont des constantes nommées.
- **`json:"-"` sur `PasswordHash`** : le tiret veut dire « ne jamais mettre ce champ dans le JSON ». Même si on renvoie un `User` entier au client, le hash n'apparaît **jamais** dans la réponse.
- **Les tags JSON** (`json:"created_at"`) : en Go les champs sont en `CamelCase`, en JSON on utilise la convention `snake_case`.

**Les erreurs métier** (`errors.go`) sont des **variables globales** créées avec `errors.New`. Elles servent de « codes » qu'on compare avec `errors.Is(err, model.ErrNotFound)`. Chaque couche peut les reconnaître sans dépendre des autres.

---

### 3.2 UserRepository (Postgres)

**Fichiers :** `internal/repository/interfaces.go`, `internal/repository/user_repo.go`

```go
type UserRepository interface {
    Create(ctx context.Context, user *model.User) (*model.User, error)
    GetByEmail(ctx context.Context, email string) (*model.User, error)
    GetByID(ctx context.Context, id int64) (*model.User, error)
}
```

**Interface = contrat.** Elle dit *ce qu'on peut faire*, pas *comment*. `PostgresUserRepo` est **une** implémentation. En Go, une struct implémente une interface **automatiquement** dès qu'elle a toutes les méthodes (pas de mot-clé `implements`).

**Points clés de `user_repo.go` :**

| Élément | Explication |
|---|---|
| `ctx context.Context` en 1er paramètre | Si le client coupe la connexion, la requête SQL est annulée automatiquement. Convention Go. |
| `$1, $2, $3` | **Requêtes paramétrées** : c'est le driver qui insère les valeurs. Protège contre l'**injection SQL**. On ne concatène jamais une valeur venant de l'utilisateur dans le SQL. |
| `RETURNING id, created_at` | PostgreSQL renvoie ce qu'il a généré lui-même (ID auto-incrémenté, date). |
| `.Scan(&user.ID, ...)` | Copie les colonnes dans les champs. Le `&` donne l'**adresse** du champ pour que `Scan` puisse écrire dedans. |
| Code `23505` → `ErrEmailTaken` | `23505` est le code PostgreSQL « violation de contrainte d'unicité ». La colonne `email` est `UNIQUE`, donc un doublon déclenche ce code. On le traduit en erreur métier → **409**. |
| `sql.ErrNoRows` → `ErrNotFound` | Aucune ligne trouvée → erreur métier → **404** (ou 401 au login). |

---

### 3.3 AuthService : Register, Login, ParseToken

**Fichier :** `internal/service/auth_service.go`

```go
type AuthService struct {
    repo      repository.UserRepository   // l'INTERFACE, pas PostgresUserRepo
    jwtSecret string
}
```

Le service dépend de l'**interface** : en production on lui donne le vrai repo Postgres, en test un faux repo en mémoire.

#### Register

Étapes, dans l'ordre :

1. **Normaliser l'email** : `strings.TrimSpace(strings.ToLower(email))` → `"  Bob@X.com "` devient `"bob@x.com"`. Sinon on pourrait créer deux comptes pour la même personne.
2. **Vérifier l'email** avec `mail.ParseAddress` **et** `addr.Address == email`.
   *Pourquoi la 2e condition ?* `ParseAddress` accepte aussi le format `"bob <bob@x.com>"`. Sans la comparaison, on stockerait `"bob <bob@x.com>"` en base et l'utilisateur ne pourrait jamais se connecter avec `bob@x.com`.
3. **Mot de passe entre 6 et 72 octets.**
   *Pourquoi 72 ?* bcrypt ne prend en compte que les 72 premiers octets. Au-delà, deux mots de passe différents mais avec le même début seraient considérés identiques. `len()` compte des **octets** (un « é » = 2 octets), c'est exactement l'unité de bcrypt.
4. **Rôle** : uniquement `buyer` ou `seller` (liste blanche). Impossible de s'inscrire en `admin`.
5. **Hacher** avec `bcrypt.GenerateFromPassword(..., bcrypt.DefaultCost)`.
6. **Enregistrer** via `repo.Create`.

#### Pourquoi bcrypt et pas SHA-256 ?

| | SHA-256 | bcrypt |
|---|---|---|
| Vitesse | Ultra rapide (milliards/seconde sur GPU) | **Volontairement lent** (~50-100 ms) |
| Sel (salt) | À gérer soi-même | **Intégré automatiquement** |
| Conséquence si la base fuit | Mots de passe cassés rapidement par force brute | Force brute très coûteuse |

Le **sel** est une valeur aléatoire ajoutée avant le hachage : deux utilisateurs avec le même mot de passe ont des hash **différents**. Il est stocké dans le hash lui-même (format `$2a$10$<sel><hash>`).

#### Login

1. Normaliser l'email, refuser les champs vides.
2. `repo.GetByEmail` :
   - **introuvable → `ErrInvalidCredentials`** (et pas `ErrNotFound`) ;
   - autre erreur (base en panne) → on la remonte telle quelle (→ 500).
3. `bcrypt.CompareHashAndPassword` : mauvais mot de passe → `ErrInvalidCredentials`.
4. Créer le JWT (voir 3.4) et le renvoyer.

**Pourquoi la même erreur pour « email inconnu » et « mauvais mot de passe » ?**
Pour ne pas révéler quels emails sont inscrits (*énumération de comptes*). Un attaquant ne peut pas savoir si l'email existe.

> **Limite connue (choix assumé)** : un email inconnu répond plus vite (pas de bcrypt) qu'un email connu (bcrypt ≈ 80 ms). Un attaquant qui mesure le temps de réponse pourrait deviner les emails inscrits (*timing attack*). La correction serait de faire un bcrypt « factice » quand l'email n'existe pas. Je ne l'ai pas implémentée, mais je sais l'expliquer.

#### ParseToken

```go
jwt.ParseWithClaims(tokenStr, claims, keyFunc,
    jwt.WithValidMethods([]string{"HS256"}))
```

- Vérifie la **signature** avec notre clé secrète.
- Vérifie l'**expiration** (`exp`) automatiquement.
- **`WithValidMethods` n'accepte que HS256** : bloque l'attaque `alg: none` (un jeton qui prétend ne pas avoir besoin de signature) et les autres algorithmes.
- Toute erreur → `ErrInvalidCredentials` : on ne dit pas au client *pourquoi* le jeton est refusé.

---

### 3.4 Le JWT expliqué

Un **JWT** (JSON Web Token) est une chaîne en 3 parties séparées par des points :

```
eyJhbGciOiJIUzI1NiJ9 . eyJ1c2VyX2lkIjo3LCJyb2xlIjoic2VsbGVyIiwiZXhwIjoxNzM0... . kX9f2...
     en-tête                         contenu (claims)                              signature
```

| Partie | Contenu | Lisible par tous ? |
|---|---|---|
| En-tête | algorithme (`HS256`) | Oui (simple base64) |
| Claims | `user_id`, `role`, `iat` (création), `exp` (expiration 24 h) | **Oui** |
| Signature | HMAC-SHA256(en-tête + claims, **clé secrète**) | — |

**Point essentiel :** le contenu d'un JWT **n'est pas chiffré**, n'importe qui peut le lire (essayer sur jwt.io). La signature garantit seulement qu'il **n'a pas été modifié**. Si quelqu'un change `"role":"buyer"` en `"role":"seller"`, la signature ne correspond plus et `ParseToken` le refuse.
→ On ne met **jamais** de données sensibles (mot de passe…) dans un JWT.

**Mes claims :**

```go
type Claims struct {
    UserID int64      `json:"user_id"`
    Role   model.Role `json:"role"`
    jwt.RegisteredClaims              // iat, exp… (champs standards)
}
```

`jwt.RegisteredClaims` est **embarqué** (pas de nom de champ) : ses champs deviennent directement accessibles (`claims.ExpiresAt`).

**Pourquoi un JWT plutôt qu'une session ?** Le serveur n'a rien à stocker : toute l'information est dans le jeton signé. On vérifie la signature et c'est tout (API *stateless*).

**Le secret** vient de la variable d'environnement `JWT_SECRET`. `config.Load()` refuse de démarrer s'il est vide — sinon les jetons seraient signés avec une clé vide et n'importe qui pourrait en fabriquer.

---

### 3.5 Les middlewares (401 / 403)

**Fichier :** `internal/middleware/auth.go`

#### Qu'est-ce qu'un middleware ?

Un code qui s'exécute **avant** le handler et qui peut **bloquer** la requête. Analogie : les vigiles d'une boîte de nuit.

```
Requête → [RequireAuth : as-tu un billet ?] → [RequireRole : es-tu VIP ?] → Handler
                  │ non → 401                        │ non → 403
```

Sans middleware, il faudrait copier la vérification du jeton dans **chaque** handler protégé → duplication, risque d'oubli.

#### Forme d'un middleware en Go

```go
func(next http.Handler) http.Handler
```

Il reçoit le handler suivant et renvoie un nouveau handler qui « l'entoure ». S'il veut laisser passer : `next.ServeHTTP(w, r)`. Sinon : il écrit l'erreur et fait `return` (le handler suivant n'est **jamais** appelé).

`RequireAuth(parser)` et `RequireRole(role)` sont des fonctions qui **fabriquent** un middleware configuré : c'est une **closure** (la fonction interne se souvient de `parser` / `role`).

#### RequireAuth → 401

1. Lit l'en-tête `Authorization`, vérifie qu'il commence par `"Bearer "` (`strings.CutPrefix`).
2. Appelle `parser.ParseToken(...)`.
3. Si OK : range les claims dans le **contexte** de la requête :
   ```go
   ctx := context.WithValue(r.Context(), ctxKey{}, claims)
   next.ServeHTTP(w, r.WithContext(ctx))
   ```
   Le contexte est **immuable** : on en crée un nouveau, et une copie de la requête qui l'utilise.

#### RequireRole → 403

Lit les claims dans le contexte et compare le rôle. **Doit être placé après `RequireAuth`.**

#### 401 vs 403 — à savoir distinguer

| Code | Signification | Exemple |
|---|---|---|
| **401 Unauthorized** | « Je ne sais pas qui tu es » | Pas de jeton, jeton expiré, signature fausse |
| **403 Forbidden** | « Je sais qui tu es, mais tu n'as pas le droit » | Un buyer qui essaie de créer un drop |

#### Détails techniques à savoir expliquer

- **`type ctxKey struct{}`** : clé de contexte **privée** (minuscule). Aucun autre package ne peut créer la même clé → pas de collision possible dans le contexte.
- **`TokenParser` (interface)** : le middleware ne dépend pas directement de `AuthService`, mais de « quelque chose qui sait vérifier un jeton ». `AuthService` la satisfait automatiquement grâce à sa méthode `ParseToken`. En test, on passe un faux parser.
- **`ClaimsFrom(ctx)`** : fonction utilisée par les handlers (les miens et ceux de Delphin) pour savoir **qui est connecté**. Elle utilise une *assertion de type* `ctx.Value(ctxKey{}).(*service.Claims)` avec `ok` → pas de panic si absent.

---

### 3.6 AuthHandler (HTTP)

**Fichier :** `internal/handler/auth_handler.go`

Le handler **traduit** entre HTTP et le service. Il n'a aucune règle métier.

#### POST /auth/register

| Situation | Code | Pourquoi |
|---|---|---|
| JSON illisible (`{pas du json`) | **400** | La requête elle-même est mal formée |
| `ErrInvalidInput` (email invalide, mdp trop court, rôle inconnu) | **422** | Le JSON est correct, mais les **valeurs** ne respectent pas les règles |
| `ErrEmailTaken` | **409** | Conflit avec une ressource existante |
| Autre erreur | **500** | Erreur technique ; détail dans les logs (`log.Printf`), **pas** dans la réponse |
| Succès | **201** | Ressource créée ; on renvoie l'utilisateur (sans hash grâce à `json:"-"`) |

#### POST /auth/login

| Situation | Code |
|---|---|
| JSON illisible | **400** |
| `ErrInvalidCredentials` ou `ErrInvalidInput` | **401** |
| Autre erreur (base en panne) | **500** — on ne dit pas « mauvais identifiants » si c'est la base qui est en panne |
| Succès | **200** + `{"token": "..."}` |

**`model.Role(req.Role)`** : *conversion de type* d'un `string` vers `model.Role` (possible car `Role` a `string` comme type sous-jacent). Elle ne vérifie rien — c'est le service qui valide.

**Ne jamais renvoyer `err.Error()` au client** pour une erreur 500 : le message pourrait révéler la structure interne (nom de table, requête SQL…).

---

### 3.7 Router et main.go (injection de dépendances)

**`router.go`** associe chaque route à son handler (Go 1.22+ accepte la méthode dans le motif) :

```go
mux.HandleFunc("POST /auth/register", auth.Register)
mux.HandleFunc("POST /auth/login", auth.Login)
```

Les routes d'auth sont **publiques** (pas de middleware) : il faut pouvoir s'inscrire sans être connecté. Un `GET /auth/login` renvoie automatiquement **405 Method Not Allowed**.

**`main.go`** construit tout, **du bas vers le haut** :

```go
userRepo    := repository.NewPostgresUserRepo(db)              // SQL
authService := service.NewAuthService(userRepo, cfg.JWTSecret) // règles
authHandler := handler.NewAuthHandler(authService)             // HTTP
mux         := handler.NewRouter(authHandler, orderHandler)    // routes
```

C'est l'**injection de dépendances** : chaque couche **reçoit** ce dont elle a besoin au lieu de le créer elle-même. C'est ce qui permet de remplacer le vrai repo par un faux dans les tests.

---

## 4. Drops

### 4.1 Drop model et statut calculé

**Fichier :** `internal/model/drop.go`

```go
type Drop struct {
    ID             int64
    Product        string
    Description    string
    PriceCents     int64      // prix en CENTIMES
    Stock          int        // paires mises en vente
    RemainingStock int        // paires encore disponibles
    OpensAt        time.Time  // heure d'ouverture de la vente
    SellerID       int64      // propriétaire
    CreatedAt      time.Time
    Status         DropStatus // CALCULÉ, pas stocké en base
}
```

**Pourquoi le prix en centimes (`int64`) et pas en `float64` ?**
Les nombres à virgule flottante ne représentent pas exactement les décimaux : en Go, `0.1 + 0.2 = 0.30000000000000004`. Pour de l'argent, on compte en **centimes entiers** : 150,00 € = `15000`. Aucune erreur d'arrondi.

**Statut calculé (`UpdateStatus`)** :

```
maintenant < OpensAt        → upcoming   (pas encore ouvert)
RemainingStock <= 0         → sold_out   (épuisé)
sinon                       → live       (en vente)
```

Le statut **n'est pas une colonne** en base : il dépend de l'heure actuelle, il serait donc faux dès la seconde suivante si on le stockait. On le recalcule à chaque lecture.

> **Point ouvert :** le statut `closed` existe mais n'est jamais calculé, car aucune colonne n'indique qu'un drop est fermé (pas de date de fin). Décision à prendre avec l'équipe / selon le sujet.

---

### 4.2 DropRepository (interface)

**Fichier :** `internal/repository/interfaces.go`

```go
type DropRepository interface {
    Create(ctx, drop *model.Drop) (*model.Drop, error)
    GetByID(ctx, id int64) (*model.Drop, error)
    List(ctx, status model.DropStatus, offset, limit int) ([]model.Drop, error)
    ListBySeller(ctx, sellerID int64, offset, limit int) ([]model.Drop, error)
    Update(ctx, drop *model.Drop) (*model.Drop, error)
    Delete(ctx, id int64) error
}
```

| Méthode | Sert à | Remarque |
|---|---|---|
| `Create` | `POST /drops` | Renvoie le drop avec `ID` et `CreatedAt` remplis |
| `GetByID` | `GET /drops/{id}` + vérifications avant `PATCH`/`DELETE` | `ErrNotFound` si absent |
| `List` | `GET /drops?status=&page=&limit=` | **Public**, filtré par **statut** |
| `ListBySeller` | (bonus, aucun endpoint ne l'utilise pour l'instant) | Filtré par **vendeur** |
| `Update` | `PATCH /drops/{id}` | Renvoie le drop à jour |
| `Delete` | `DELETE /drops/{id}` | `ErrNotFound` si rien n'a été supprimé |

**À ne pas confondre :** `ListByBuyer` est dans `OrderRepository` (partie Delphin) : elle liste des **commandes** (table `orders`) pour `GET /me/orders`, pas des drops.

**Pourquoi aucune règle métier dans le repo ?** Le repo ne sait pas qui est propriétaire ni si c'est trop tard pour modifier. Le **service** fait : `GetByID` → vérifier les règles → `Update`.

---

### 4.3 PostgresDropRepo (SQL)

**Fichier :** `internal/repository/drop_repo.go`

Même style que `user_repo.go`.

#### Lire 1 ligne vs plusieurs lignes

| 1 ligne (`Create`, `GetByID`, `Update`) | Plusieurs lignes (`List`, `ListBySeller`) |
|---|---|
| `QueryRowContext(...).Scan(...)` | `rows, err := QueryContext(...)` |
| | `defer rows.Close()` **obligatoire** |
| | `for rows.Next() { rows.Scan(...) }` |
| | `rows.Err()` à la fin |

- **`defer rows.Close()`** : `rows` garde une connexion ouverte. Sans `Close`, on « fuit » des connexions ; au bout de 25 (`SetMaxOpenConns(25)`), l'API se bloque.
- **`rows.Err()`** : `rows.Next()` renvoie `false` à la fin normale **ou** en cas d'erreur réseau. `rows.Err()` permet de faire la différence.
- **`drops := []model.Drop{}`** (et pas `var drops []model.Drop`) : s'il n'y a aucun résultat, le JSON vaut `[]` et non `null`.
- **`scanDrops`** : fonction d'aide privée (minuscule) partagée par `List` et `ListBySeller`, pour ne pas écrire la même boucle deux fois. Si on ajoute une colonne, on ne modifie le `Scan` qu'à **un seul** endroit.

#### Alignement colonnes / paramètres / champs

```
seller_id  product  description  price_cents  stock  remaining_stock  opens_at
   $1        $2         $3           $4         $5          $6           $7
SellerID   Product  Description  PriceCents   Stock  RemainingStock   OpensAt
```

Si une seule position est décalée, les données sont mélangées (le prix dans le stock…) et l'erreur n'apparaît **qu'à l'exécution**, pas à la compilation.

#### Le filtre de statut dans `List`

Le statut est calculé en Go, mais on doit filtrer **en SQL** — sinon la pagination serait fausse (on demande 10 drops, on en filtre 7 en Go, il en reste 3).

| Statut | Condition SQL (= règles de `UpdateStatus`) |
|---|---|
| `upcoming` | `opens_at > NOW()` |
| `live` | `opens_at <= NOW() AND remaining_stock > 0` |
| `sold_out` | `opens_at <= NOW() AND remaining_stock = 0` |
| `closed` | `FALSE` (aucun pour l'instant) |
| `""` (pas de filtre) | `TRUE` |

**Est-ce une injection SQL ?** Non. La condition est **concaténée**, mais elle provient uniquement de **nos chaînes fixes** choisies par un `switch`. La valeur du client sert juste à choisir une branche, elle n'est **jamais** copiée dans la requête. Les valeurs variables (`limit`, `offset`) passent toujours par `$1`, `$2`.

**`ORDER BY opens_at, id`** : sans ordre fixe, PostgreSQL peut renvoyer les lignes dans n'importe quel ordre → la page 2 pourrait contenir des drops déjà vus en page 1. `id` départage deux drops à la même heure.

#### Update et Delete

- **`Update`** : `UPDATE ... WHERE id = $7 RETURNING seller_id, created_at`. `seller_id` n'est **pas** dans le `SET` : le propriétaire ne change jamais.
- **`Delete`** : `ExecContext` (requête sans résultat) puis **`RowsAffected()`** : si 0 ligne supprimée → l'ID n'existait pas → `ErrNotFound`.

---

### 4.4 DropService (règles métier)

**Fichier :** `internal/service/drop_service.go`

C'est ici que sont **toutes les règles** de `architecture.md`.

#### Les structs d'entrée

```go
type CreateDropInput struct { Product, Description string; PriceCents int64; Stock int; OpensAt time.Time }
type UpdateDropInput struct { Product *string; Description *string; PriceCents *int64; Stock *int; OpensAt *time.Time }
```

**Pourquoi pas directement `model.Drop` ?** Pour que le client **ne puisse pas** choisir `ID`, `SellerID`, `RemainingStock` ou `CreatedAt`. Seuls les champs autorisés existent dans l'entrée.

**Pourquoi des pointeurs dans `UpdateDropInput` ?** `PATCH` = mise à jour **partielle**. Avec un `int`, impossible de distinguer « stock non envoyé » et « stock = 0 » (les deux valent 0). Avec `*int` :
- `nil` → champ non envoyé → on ne touche pas ;
- `&0` → envoyé avec la valeur 0 → la validation le refusera.

`encoding/json` laisse automatiquement le pointeur à `nil` si le champ est absent du JSON.

#### Validation (`validateDrop`)

| Règle | Erreur |
|---|---|
| Produit non vide (après `TrimSpace`), max 200 caractères | `ErrInvalidInput` |
| Prix > 0 | `ErrInvalidInput` |
| Stock > 0 | `ErrInvalidInput` |
| Ouverture **dans le futur** | `ErrInvalidInput` |

Pour un `PATCH`, on valide **le drop final** (après application des changements), pas seulement les champs envoyés.

#### Create

- `SellerID` = **l'ID venant du JWT** (passé par le handler), jamais du body → impossible de créer un drop au nom d'un autre vendeur.
- `RemainingStock = Stock` : rien n'est encore vendu.

#### List (pagination)

- Statut inconnu (`?status=toto`) → `ErrInvalidInput` → **400**.
- `page >= 1`, `1 <= limit <= 100`. Le plafond de 100 empêche un client de demander `limit=1000000` et de surcharger la base.
- **`offset = (page - 1) * limit`** : page 1 → offset 0, page 3 avec limit 10 → offset 20 (on saute les 20 premiers).
- *Qui fait quoi :* `page` est une notion d'**API** (handler/service), `offset` une notion **SQL** (repository).

#### Update / Delete : `ownedDropBeforeOpening`

Fonction partagée qui fait les 3 vérifications **dans cet ordre** :

```
1. Le drop existe ?              non → ErrNotFound      → 404
2. C'est MON drop ?              non → ErrForbidden     → 403
3. Il n'est pas encore ouvert ?  non → ErrAlreadyOpened → 409
```

**Pourquoi 403 avant 409 ?** Un vendeur qui n'est pas propriétaire ne doit rien apprendre sur l'état du drop d'un autre.

Dans `Update`, si le stock change : `RemainingStock = Stock`, car on est forcément **avant l'ouverture** (sinon 409), donc aucune commande n'a pu être passée.

---

### 4.5 DropHandler (à faire)

**Fichier :** `internal/handler/drop_handler.go` — actuellement du **code commenté qui ne correspond pas** au model (champs `Name`, `Files`…). À réécrire.

**Ce qu'il devra faire :**

| Endpoint | Lit | Codes |
|---|---|---|
| `GET /drops` | `?status=&page=&limit=` (`r.URL.Query()`) | 200, 400 |
| `GET /drops/{id}` | `{id}` (`r.PathValue("id")`) | 200, 404 |
| `POST /drops` | JSON + utilisateur (`middleware.ClaimsFrom`) | **201 + en-tête `Location: /drops/42`**, 400, 401, 403, 422 |
| `PATCH /drops/{id}` | `{id}` + JSON partiel + utilisateur | 200, 403, 404, 409, 422 |
| `DELETE /drops/{id}` | `{id}` + utilisateur | **204** (sans corps), 403, 404, 409 |

Puis dans `router.go`, protéger les routes d'écriture :

```go
auth   := middleware.RequireAuth(authService)
seller := middleware.RequireRole(model.RoleSeller)
mux.Handle("POST /drops", auth(seller(http.HandlerFunc(drop.Create))))
```

Les middlewares s'emboîtent comme des poupées russes : `auth` s'exécute en premier.

---

## 5. Sécurité : ce que j'ai protégé et pourquoi

| Menace | Protection | Où |
|---|---|---|
| Vol de la base → mots de passe lisibles | **bcrypt** (lent + sel) | `auth_service.go` |
| Hash renvoyé au client | `json:"-"` sur `PasswordHash` | `model/user.go` |
| Injection SQL | Requêtes paramétrées `$1, $2…` | repositories |
| Énumération de comptes au login | Même erreur (401) pour email inconnu et mauvais mdp | `auth_service.go` |
| Énumération par temps de réponse | ⚠️ **Non traité** (limite connue, voir 3.3) | — |
| Jeton modifié (`buyer` → `seller`) | Signature HMAC vérifiée par `ParseToken` | `auth_service.go` |
| Attaque `alg: none` | `jwt.WithValidMethods(HS256)` | `auth_service.go` |
| Jeton volé utilisable à vie | Expiration 24 h (`exp`) | `auth_service.go` |
| Secret JWT vide | `config.Load()` refuse de démarrer | `config.go` |
| Inscription en `admin` | Liste blanche des rôles | `auth_service.go` |
| Créer/modifier le drop d'un autre | `SellerID` vient du JWT ; vérification propriétaire (403) | `drop_service.go` |
| Fuite d'erreurs internes | 500 avec message générique, détail dans les logs | handlers |
| Surcharge par pagination | `limit` plafonné à 100 | `drop_service.go` |

---

## 6. Git : ce qui s'est passé et ce que j'ai appris

| Situation | Ce qui s'est passé | Leçon |
|---|---|---|
| `git pull` | « Already up to date » : n'a rien changé | `pull` = `fetch` + `merge`. `git reflog` montre ce qui s'est réellement passé. |
| Annuler un commit poussé | `git revert` : crée un **nouveau** commit qui défait l'ancien | Sûr sur une branche partagée : n'efface pas l'historique. |
| Merge de `main` non voulu | Créé par le bouton « Update branch » de GitHub ; supprimé avec `git reset --soft` + `git push --force-with-lease` | `--force-with-lease` refuse d'écraser si quelqu'un a poussé entre-temps (plus sûr que `--force`). `--soft` garde les fichiers. |
| Commit sans `go.mod`/`go.sum` | Le code poussé importe `jwt`/`bcrypt` mais `go.mod` n'est pas commité | Toujours commiter `go.mod` + `go.sum` avec le code qui utilise une nouvelle dépendance. |
| Fichiers « non modifiés » à la relecture | Fichiers non enregistrés dans l'éditeur | Activer l'enregistrement automatique ; vérifier avec `git status`. |
| Code collé cassé (`newline in string`) | Le terminal coupe les longues lignes au copier-coller | Une chaîne `"..."` ne peut pas contenir de retour à la ligne ; copier depuis `/export`. |

**Bonne pratique :** un commit = un sujet (Auth d'un côté, Drops de l'autre). Si un bug apparaît, on peut annuler un sujet sans perdre l'autre.

---

## 7. État des tâches

### Authentification

| Tâche | État |
|---|---|
| bcrypt | ✅ |
| JWT (génération + validation) | ✅ |
| Middleware 401 / 403 | ✅ |
| `POST /auth/register`, `POST /auth/login` | ✅ code (à tester avec `scripts/test_auth.ps1` + base lancée) |
| **Commit `go.mod`, `go.sum`, handler, router, main** | ⚠️ **à faire** |

### Drops

| Tâche | État |
|---|---|
| Model + statut calculé | ✅ (`closed` à décider) |
| Interface `DropRepository` | ✅ commité |
| `PostgresDropRepo` (SQL) | ✅ commité (pas encore testé sur une vraie base) |
| `DropService` (validation, propriétaire, 409) | ✅ commité |
| `DropHandler` (5 endpoints) | ❌ |
| Routes + `main.go` | ❌ |
| `GET /drops/{id}/stats` | ❌ (à coordonner avec Delphin : table `orders`) |

### Tests

| Tâche | État |
|---|---|
| Tests en table du service Auth | 🟡 fichier présent, à relire/comprendre |
| Tests middleware + handler Auth (`httptest`) | 🟡 fichiers présents, à relire/comprendre |
| Tests du service Drops | ❌ |
| Tests des handlers Drops | ❌ |

### Coordination équipe

- Delphin : `NewRouter` prend maintenant `auth` en paramètre ; il récupère l'acheteur avec `middleware.ClaimsFrom(r.Context())`.
- Décider quelle version de `auth_handler.go` garder (la mienne ou celle de DKSL23 dans `main`).
- Décider la signification de `closed`.

---

## 8. Questions probables à l'oral et réponses

**« Pourquoi une architecture en couches ? »**
Séparation des responsabilités : le handler gère HTTP, le service les règles, le repository le SQL. On peut tester le service sans base (faux repo via l'interface) et changer une couche sans toucher les autres.

**« Pourquoi des interfaces pour les repositories ? »**
Le service dépend d'un contrat, pas d'une implémentation. En production on injecte Postgres, en test un faux repo en mémoire. En Go, l'implémentation est implicite (pas de `implements`).

**« Comment stockez-vous les mots de passe ? »**
Hachés avec bcrypt (lent et salé). Jamais en clair, jamais renvoyés (`json:"-"`). Limite à 72 octets car bcrypt ignore la suite.

**« Pourquoi bcrypt et pas SHA-256 ? »**
SHA-256 est trop rapide : des milliards d'essais par seconde. bcrypt est volontairement lent et intègre un sel, ce qui rend la force brute très coûteuse.

**« Comment fonctionne votre authentification ? »**
Au login, on vérifie le mot de passe avec bcrypt puis on renvoie un JWT signé HS256 contenant `user_id`, `role` et une expiration de 24 h. Pour les routes protégées, le client envoie `Authorization: Bearer <jeton>` ; le middleware vérifie la signature et l'expiration, puis met l'utilisateur dans le contexte de la requête.

**« Le contenu d'un JWT est-il secret ? »**
Non, il est seulement encodé en base64, n'importe qui peut le lire. La signature empêche de le **modifier**. On n'y met donc aucune donnée sensible.

**« Différence entre 401 et 403 ? »**
401 : non authentifié (pas de jeton ou jeton invalide). 403 : authentifié mais pas autorisé (buyer sur une route seller, ou vendeur qui modifie le drop d'un autre).

**« Différence entre 400 et 422 ? »**
400 : la requête est illisible (JSON mal formé, `?page=abc`). 422 : le JSON est valide mais les valeurs violent les règles (prix négatif, email invalide).

**« Pourquoi la même erreur pour email inconnu et mauvais mot de passe ? »**
Pour ne pas révéler quels comptes existent. Limite : le temps de réponse diffère (timing attack) ; la correction serait un bcrypt factice.

**« Comment évitez-vous l'injection SQL ? »**
Toutes les valeurs passent par des paramètres `$1, $2…`. Dans `List`, la seule partie concaténée est une condition choisie parmi nos propres chaînes fixes par un `switch`, jamais une valeur du client.

**« Pourquoi le prix en centimes ? »**
Les `float` ont des erreurs d'arrondi (`0.1 + 0.2 ≠ 0.3`). En centimes entiers, les calculs d'argent sont exacts.

**« Pourquoi le statut n'est pas stocké en base ? »**
Il dépend de l'heure actuelle : stocké, il deviendrait faux à l'ouverture du drop. On le calcule à chaque lecture (`UpdateStatus`) et on le traduit en conditions SQL pour filtrer.

**« Comment fonctionne la pagination ? »**
Le client envoie `page` et `limit` ; le service vérifie les bornes (limit ≤ 100) et calcule `offset = (page - 1) * limit` ; le repository fait `LIMIT $1 OFFSET $2` avec un `ORDER BY` fixe pour que les pages soient stables.

**« Comment un vendeur est-il empêché de modifier le drop d'un autre ? »**
L'ID du vendeur vient du JWT (pas du body). Le service lit le drop, compare `drop.SellerID` avec l'ID du JWT → 403 si différent. Puis il vérifie que le drop n'est pas ouvert → 409 sinon.

**« Pourquoi des pointeurs dans la requête PATCH ? »**
Pour distinguer « champ non envoyé » (`nil`, on ne change rien) de « champ envoyé à 0 » (on change, et la validation refuse).

**« Pourquoi `defer rows.Close()` ? »**
Pour rendre la connexion au pool même en cas d'erreur. Sinon on fuit des connexions et l'API finit par se bloquer.

**« Qu'est-ce que l'injection de dépendances ? »**
Dans `main.go`, on construit db → repo → service → handler → router, et chaque objet reçoit ses dépendances en paramètre au lieu de les créer. Ça permet d'injecter des faux en test.

---

## 9. Glossaire

| Terme | Définition |
|---|---|
| **bcrypt** | Algorithme de hachage de mots de passe, volontairement lent, avec sel intégré. |
| **Sel (salt)** | Valeur aléatoire ajoutée avant le hachage : même mot de passe → hash différents. |
| **JWT** | Jeton signé contenant des informations (claims) ; vérifiable sans stockage côté serveur. |
| **Claims** | Les informations contenues dans un JWT (`user_id`, `role`, `exp`…). |
| **HS256** | Signature HMAC-SHA256 avec une clé secrète partagée. |
| **Middleware** | Code exécuté avant le handler, qui peut bloquer la requête. |
| **Closure** | Fonction qui « se souvient » des variables de la fonction qui l'a créée. |
| **Contexte (`context.Context`)** | Objet qui accompagne une requête : annulation, délais, valeurs (ex. utilisateur connecté). |
| **Interface** | Contrat listant des méthodes ; implémentée implicitement par toute struct qui les possède. |
| **Injection de dépendances** | Donner à un objet ce dont il a besoin au lieu qu'il le crée lui-même. |
| **Requête paramétrée** | SQL avec `$1, $2` ; les valeurs sont envoyées séparément → pas d'injection. |
| **Injection SQL** | Attaque qui insère du SQL dans une valeur pour exécuter des commandes non prévues. |
| **Timing attack** | Déduire une information secrète à partir du temps de réponse. |
| **Pagination** | Découper une liste en pages (`LIMIT` / `OFFSET`). |
| **`RETURNING`** | Clause PostgreSQL qui renvoie des colonnes après un `INSERT`/`UPDATE`. |
| **`RowsAffected`** | Nombre de lignes modifiées/supprimées par une requête. |
| **Test en table** | Un tableau de cas + une boucle `t.Run` qui les exécute tous. |
| **`httptest`** | Package Go pour tester des handlers sans lancer de serveur. |
| **`git revert`** | Crée un commit qui annule un commit précédent, sans réécrire l'historique. |
| **`--force-with-lease`** | Force-push qui refuse si la branche distante a changé entre-temps. |
