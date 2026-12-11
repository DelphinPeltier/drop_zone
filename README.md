# DropZone — API des ventes flash en Go

Projet du module « Développement Web et API avec Go » (ESGI 2e année), réalisé par **Ayman** (Authentification & Drops) et **Delphin** (Commandes, Concurrence & Simulateur `rush`).

DropZone est une API REST JSON écrite avec la bibliothèque standard Go (`net/http`, `database/sql`, `sync`, `context`) garantissant **l'absence totale de survente** lors d'une ruée simultanée sur un stock limité.

---

## Prérequis

- Go 1.22+
- Docker & Docker Compose (PostgreSQL 16)

---

## Lancer le projet

### 1. Démarrer PostgreSQL

```bash
docker compose up -d
```

### 2. Configurer les variables d'environnement

Copiez `.env.example` vers `.env` et adaptez vos valeurs locales (ne jamais commiter `.env`) :

```bash
cp .env.example .env
```

| Variable | Obligatoire | Défaut | Description |
| --- | --- | --- | --- |
| `PORT` | Non | `8080` | Port d'écoute HTTP de l'API |
| `DATABASE_URL` | **Oui** | — | Chaîne de connexion PostgreSQL (`postgres://user:pass@localhost:5432/dropzone?sslmode=disable`) |
| `JWT_SECRET` | **Oui** | — | Clé secrète HMAC-SHA256 pour signer les jetons JWT |
| `PAYMENT_WORKERS` | Non | `5` | Nombre de goroutines dans le pool de paiement |
| `RESERVATION_TTL` | Non | `15s` | Délai avant expiration automatique d'une commande `reserved` |
| `UNSAFE_NO_LOCK` | Non | `false` | Bonus soutenance (mode sans verrou) |

### 3. Démarrer l'API

```bash
go run ./cmd/api
```

Au démarrage, le schéma SQL (`internal/database/schema.sql`) est embarqué via `//go:embed` et exécuté automatiquement (`CREATE TABLE IF NOT EXISTS`).  
Sur `Ctrl+C`, l'API effectue un **arrêt propre** : elle cesse d'accepter les requêtes HTTP, ferme le channel de paiement et attend que les workers terminent les paiements en cours avant de fermer PostgreSQL.

---

## Endpoints de l'API

Toutes les erreurs suivent le format JSON uniforme : `{"error": "Conflict", "message": "..."}`.

| Méthode & Route | Rôle | Succès | Erreurs principales |
| --- | --- | --- | --- |
| `GET /health` | public | `200` | — |
| `POST /auth/register` | public | `201` | `400`, `409`, `422` |
| `POST /auth/login` | public | `200` + JWT | `400`, `401` |
| `GET /drops?status=...&page=...&limit=...` | public | `200` (paginé) | `400`, `422` |
| `GET /drops/{id}` | public | `200` | `400`, `404` |
| `POST /drops` | `seller` | `201` + `Location` | `400`, `401`, `403`, `422` |
| `PATCH /drops/{id}` | vendeur du drop | `200` | `400`, `403`, `404`, `409`, `422` |
| `DELETE /drops/{id}` | vendeur du drop | `204` | `400`, `403`, `404`, `409` |
| `GET /drops/{id}/stats` | vendeur du drop | `200` | `400`, `403`, `404` |
| `POST /drops/{id}/orders` | `buyer` | `201` (`reserved`) | `400`, `401`, `403`, `404`, `409` |
| `GET /orders/{id}` | acheteur de la commande | `200` | `400`, `401`, `403`, `404` |
| `GET /me/orders?page=...&limit=...` | connecté | `200` (paginé) | `401` |
| `POST /orders/{id}/pay` | acheteur de la commande | `202` (`payment_pending`) | `400`, `401`, `403`, `404`, `409` |
| `POST /orders/{id}/cancel` | acheteur de la commande | `200` (`cancelled`) | `400`, `401`, `403`, `404`, `409` |

Le contrat OpenAPI 3.0 complet (importable dans Bruno, Postman ou Swagger UI) est disponible dans [docs/collection/openapi.yaml](docs/collection/openapi.yaml).

---

## Lancer le simulateur `rush`

### Scénario 1 — Ruée massive (1 000 acheteurs sur un drop)

```bash
go run ./cmd/rush \
  -url http://localhost:8080 \
  -drop 1 \
  -buyers 1000 \
  -workers 200 \
  -seller-email vendeur@dropzone.test \
  -seller-password secret123
```

`rush` inscrit et connecte les acheteurs en JWT, déclenche toutes les réservations simultanément, lance les paiements sur les commandes acceptées, interroge `GET /drops/{id}/stats` et **quitte avec le code de sortie `1` en cas de survente**.

### Scénario 2 — Un même acheteur envoie 50 commandes simultanées (règle 2)

```bash
go run ./cmd/rush \
  -url http://localhost:8080 \
  -drop 1 \
  -workers 50 \
  -scenario single
```

Vérifie qu'au maximum **1 commande** est acceptée (`201`) et que les 49 autres reçoivent `409 Conflict` (code de sortie `1` si la règle est violée).

---

## Tests & Qualité

```bash
go vet ./...
go test -race -v ./...
```

- Tests unitaires en table des services (`auth_service_test.go`, `order_service_test.go`).
- Tests des middlewares JWT/rôles (`auth_test.go`).
- Tests HTTP avec `net/http/httptest` (`auth_handler_test.go`, `order_handler_test.go`).
- Test de concurrence obligatoire : **500 goroutines sur un drop de 50 paires** (vérifie exactement 50 acceptées, 0 survente, 0 data race).

---

## Documentation

- Architecture détaillée et schéma anti-survente : [docs/architecture.md](docs/architecture.md)
- Contrat OpenAPI 3.0 (Bruno / Postman) : [docs/collection/openapi.yaml](docs/collection/openapi.yaml)
