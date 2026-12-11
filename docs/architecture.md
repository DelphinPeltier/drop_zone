# Architecture — DropZone

## 1. Vue d'ensemble et architecture en couches

DropZone suit une architecture stricte en **3 couches reliées par des interfaces**, afin de séparer le protocole HTTP, les règles métier et l'accès SQL, et de permettre des tests unitaires sans base de données.

```mermaid
flowchart TD
    Client["Client HTTP / Simulateur cmd/rush"]
    MW["Middlewares HTTP (RequireAuth JWT / RequireRole)"]
    H["Handlers HTTP (internal/handler)"]
    S["Services métier (internal/service)"]
    R["Repositories SQL (internal/repository)"]
    DB[("PostgreSQL (drops, orders, users)")]
    CH(("Channel paymentCh"))
    WP["Pool de N workers de paiement (internal/worker)"]
    EXP["Goroutine d'expiration (internal/worker)"]

    Client -->|HTTP JSON| MW
    MW -->|r.Context + Claims| H
    H -->|Interfaces / DTO| S
    S -->|Interfaces Repository| R
    R -->|Transactions SQL| DB
    S -->|POST /pay : orderID| CH
    CH --> WP
    WP -->|CompletePayment| R
    EXP -->|Ticker : ExpireOldReservations| R
```

### Rôle de chaque couche
- **`internal/handler`** : décode les requêtes HTTP (URL, query params, JSON), extrait l'utilisateur authentifié via `middleware.ClaimsFrom(r.Context())`, appelle le service et traduit les erreurs métier (`internal/model/errors.go`) en codes HTTP (`400`, `401`, `403`, `404`, `409`, `422`, `500`). Aucune requête SQL n'y figure.
- **`internal/service`** : porte toutes les règles métier (validation, hachage `bcrypt`, JWT, vérification de propriété, protection concurrente par `sync.Mutex`, envoi asynchrone dans `paymentCh`). Dépend uniquement des **interfaces** définies dans `internal/repository/interfaces.go`.
- **`internal/repository`** : seule couche qui accède à `*sql.DB` (PostgreSQL via `pgx/v5/stdlib`). Gère les transactions SQL, les verrous atomiques en base et le mapping vers `internal/model`.
- **`internal/worker`** : tâches concurrentes d'arrière-plan (`PaymentPool` et `StartExpirationWorker`).
- **`cmd/api/main.go`** : assemble les dépendances, lance les workers et orchestre l'arrêt propre (`Graceful Shutdown`).

---

## 2. Comment nous garantissons l'absence de survente

La promesse centrale de DropZone est l'invariant :

> **À tout instant : `réservées + en paiement + payées <= stock du drop`**  
> **Et au maximum 1 paire active par acheteur et par drop.**

Nous combinons **trois niveaux de protection complémentaires** lors d'une réservation (`POST /drops/{id}/orders`) :

```mermaid
sequenceDiagram
    participant G as 1 000 Goroutines HTTP
    participant S as OrderService (sync.Mutex)
    participant R as PostgresOrderRepo (BeginTx)
    participant DB as PostgreSQL

    G->>S: Reserve(dropID, buyerID)
    Note over S: s.mu.Lock() / defer s.mu.Unlock()<br/>1 seule goroutine en section critique
    S->>R: repo.Reserve(ctx, dropID, buyerID)
    R->>DB: BEGIN TRANSACTION
    R->>DB: SELECT opens_at FROM drops WHERE id = $1
    Note over R: Vérifie existence (404)<br/>et ouverture opens_at <= NOW() (409)
    R->>DB: UPDATE drops SET remaining_stock = remaining_stock - 1<br/>WHERE id = $1 AND remaining_stock > 0
    Note over DB: Verrou de ligne PostgreSQL +<br/>CHECK (remaining_stock >= 0)<br/>Si 0 ligne modifiée → ErrOutOfStock (409)
    R->>DB: INSERT INTO orders (drop_id, buyer_id, status='reserved')
    Note over DB: Index unique partiel idx_orders_active_unique<br/>sur (drop_id, buyer_id) WHERE status IN ('reserved','payment_pending','paid')<br/>Si code 23505 → ROLLBACK + ErrAlreadyOrdered (409)
    R->>DB: COMMIT
    R-->>S: *model.Order (201 Created)
    S-->>G: Réponse JSON 201
```

### Détail des 3 verrous
1. **Verrou mémoire Go (`sync.Mutex` dans `OrderService`)** : sérialise les réservations et annulations au sein du processus Go. Validé par le test de concurrence à 500 goroutines avec `go test -race ./...` (le mock de test n'a volontairement aucun verrou interne).
2. **Décrémentation atomique + transaction SQL (`PostgresOrderRepo.Reserve`)** :
   - `UPDATE drops SET remaining_stock = remaining_stock - 1 WHERE id = $1 AND remaining_stock > 0` pose un verrou de ligne en base et vérifie `RowsAffected() == 0`.
   - Une contrainte `CHECK (remaining_stock >= 0 AND remaining_stock <= stock)` sur la table `drops` interdit matériellement un stock négatif.
   - En cas d'erreur sur l'`INSERT` (ex. double commande), `defer tx.Rollback()` annule automatiquement le `-1` sur `remaining_stock`.
3. **Unicité en base pour la règle « 1 paire par acheteur et par drop »** :
   - Un index unique partiel PostgreSQL :
     ```sql
     CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_active_unique
         ON orders (drop_id, buyer_id)
         WHERE status IN ('reserved', 'payment_pending', 'paid');
     ```
   - Empêche toute double commande active même sous forte concurrence (code PostgreSQL `23505` traduit en `409 Conflict`), tout en conservant l'historique des commandes expirées, annulées ou refusées.

---

## 3. Cycle de vie d'une commande, paiement asynchrone et restitution du stock

```mermaid
stateDiagram-v2
    [*] --> reserved : POST /drops/{id}/orders (stock - 1)
    reserved --> payment_pending : POST /orders/{id}/pay (202 + push paymentCh)
    reserved --> expired : Goroutine d'expiration (TTL dépassé, stock + 1)
    reserved --> cancelled : POST /orders/{id}/cancel (stock + 1)
    payment_pending --> paid : Worker paiement accepté (90%)
    payment_pending --> payment_failed : Worker paiement refusé (10%, stock + 1)
    paid --> [*]
    payment_failed --> [*]
    expired --> [*]
    cancelled --> [*]
```

- **Transitions atomiques** : chaque `UPDATE orders` vérifie le statut attendu dans le `WHERE` (`WHERE id = $2 AND status = 'reserved'`), ce qui empêche toute course entre l'expiration automatique, l'annulation et le paiement.
- **Restitution transactionnelle** : `Cancel`, `CompletePayment(succeeded=false)` et `ExpireOldReservations` mettent à jour le statut de la commande **et** réincrémentent `drops.remaining_stock` dans une seule transaction SQL.

---

## 4. Arrêt propre (Graceful Shutdown)

Sur réception de `Ctrl+C` (`os.Interrupt`) ou `SIGTERM` (`signal.NotifyContext` dans `cmd/api/main.go`) :
1. **`appCtx` est annulé** → la goroutine d'expiration (`StartExpirationWorker`) quitte proprement son `select` et stoppe son `time.Ticker`.
2. **`srv.Shutdown(shutdownCtx)`** → le serveur HTTP cesse d'accepter de nouvelles connexions et laisse jusqu'à 10s aux requêtes en cours pour se terminer. Plus aucun handler ne peut donc écrire dans `paymentCh`.
3. **`close(paymentCh)`** → signale aux N workers de paiement qu'aucun nouveau ticket n'arrivera.
4. **`paymentPool.Wait()`** → bloque l'arrêt jusqu'à ce que tous les paiements déjà en cours soient persistés en base.
5. **`defer db.Close()`** → ferme proprement le pool PostgreSQL.
