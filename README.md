projet go 
réaliser par Ayman et Delphin


  1. Ayman — Authentification & Drops
  Authentification & Sécurité

  • Hachage des mots de passe avec bcrypt.
  • JWT avec github.com/golang-jwt/jwt/v5 (génération et validation).
  • Middlewares HTTP :
      • Extraction et validation du token JWT (renvoie 401 si absent/invalide).
      • Contrôle des rôles buyer / seller (renvoie 403 si mauvais rôle).
  • Endpoints Auth :
      • POST /auth/register (public) → 201 (erreurs : 400, 409 e-mail déjà pris, 422).
      • POST /auth/login (public) → 200 + jeton JWT (erreur : 401).
  
  
  Gestion des Drops

  • Modèle & statut calculé : upcoming, live, sold_out, closed (à partir de l'heure d'ouverture et du stock disponible).
  • Validation des données (prix, stock, date d'ouverture, etc.).
  • Règles métier vendeur :
      • Seul un seller peut créer un drop.
      • Seul le vendeur propriétaire du drop peut le modifier (avant son ouverture uniquement, sinon 409), le supprimer et
      consulter ses stats.
  • Endpoints Drops :
      • GET /drops?status=...&page=...&limit=... (public) → 200 liste paginée (erreur : 400).
      • GET /drops/{id} (public) → 200 (erreur : 404).
      • POST /drops (seller) → 201 + en-tête Location (erreurs : 401, 403, 422).
      • PATCH /drops/{id} (vendeur du drop) → 200 (erreurs : 403, 404, 409 si déjà ouvert).
      • DELETE /drops/{id} (vendeur du drop) → 204 (erreurs : 403, 404, 409 si déjà ouvert).
      • GET /drops/{id}/stats (vendeur du drop) → 200 : stock, réservées, en paiement, payées, restantes, chiffre d'affaires
      (erreurs : 403, 404) (à coordonner avec la table orders de Delphin).
  Tests & Qualité (partie Gabriel)

  • Architecture handler → service → repository
  • Tests unitaires en table des services Auth et Drops.
  • Tests des handlers avec net/http/httptest (codes de statut, rôles 401/403, pagination, validation).



  2. Delphin — Commandes & Concurrence

  Gestion des Commandes & Règles métier

  • Cycle de vie d'une commande : reserved → payment_pending → paid ou payment_failed ; reserved → expired ou cancelled.
  • Restitution au stock : toute commande payment_failed, expired ou cancelled rend sa paire au stock.
  • Règles métier :
      • Jamais de survente : réservées + en paiement + payées <= stock.
      • 1 paire max par acheteur et par drop (même avec 50 requêtes simultanées).
      • Pas avant l'heure : refuser si le drop n'est pas encore ouvert (409).
  • Endpoints Commandes :
      • POST /drops/{id}/orders (buyer) → 201 commande reserved (erreurs : 404, 409 épuisé / pas encore ouvert / déjà
      commandé).
      • GET /orders/{id} (acheteur de la commande uniquement) → 200 (erreurs : 403, 404).
      • GET /me/orders (connecté) → 200 liste paginée (erreur : 401).
      • POST /orders/{id}/pay (acheteur de la commande) → 202 Accepted immédiat (erreurs : 404, 409 statut incompatible).
      • POST /orders/{id}/cancel (acheteur de la commande) → 200 + restitution stock (erreurs : 404, 409).


  Concurrence & Temps réel backend

  • Double protection du stock :
      • Dans le code avec sync.Mutex.
      • En base de données via transaction SQL ou UPDATE ... WHERE stock > 0 + contrainte d'unicité (drop_id, buyer_id) active.
  • Pool de N workers de paiement :
      • POST /orders/{id}/pay pousse la commande dans un channel et répond 202.
      • Les workers consomment le channel, simulent un délai aléatoire + ~10 % de refus (paid vs payment_failed + remise en
      stock).
  • Goroutine d'expiration :
      • Tourne en arrière-plan pour expirer les commandes reserved au-delà du délai configurable (variable d'env) et remettre
      les paires en stock.
  • Arrêt propre (Graceful Shutdown) :
      • signal.NotifyContext + http.Server.Shutdown : sur Ctrl+C, l'API n'accepte plus de requêtes, ferme/draine le channel,
      laisse les workers terminer les paiements en cours, puis stoppe proprement.

  Simulateur cmd/rush
  • Création des acheteurs (ou lecture depuis un fichier).
  • Envoi massif simultané de commandes : goroutines, sync.WaitGroup, http.Client partagé.
  • Lancement des paiements, comptage des codes HTTP, affichage du bilan.
  • Vérification de l'invariant via GET /drops/{id}/stats (code de sortie 1 en cas de survente).
  • Second scénario obligatoire : un même acheteur qui envoie 50 commandes simultanées (doit n'en obtenir qu'une seule).

  Tests & Qualité (partie Delphin)

  • Architecture handler → service → repository + interfaces pour orders.
  • Tests unitaires en table du service Orders.
  • Tests des handlers avec net/http/httptest.
  • Test de concurrence obligatoire : 500 goroutines commandent sur un drop de 50 paires → vérifier qu'exactement 50 commandes
  sont acceptées, lancé avec go test -race ./....
  
  
instealler la bd 
``
docker run --name some-postgres -p 5432:5432 -e POSTGRES_PASSWORD=nous -d postgres
``
