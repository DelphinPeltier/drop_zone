package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"
)

type dropStats struct {
	Stock          int   `json:"stock"`
	Reserved       int   `json:"reserved"`
	PaymentPending int   `json:"payment_pending"`
	Paid           int   `json:"paid"`
	PaymentFailed  int   `json:"payment_failed"`
	Remaining      int   `json:"remaining"`
	RevenueCents   int64 `json:"revenue_cents"`
}

type orderRef struct {
	orderID int64
	token   string
}

func registerAndLogin(client *http.Client, baseURL, email, password, role string) (string, error) {
	regBody, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
		"role":     role,
	})
	resp, err := client.Post(baseURL+"/auth/register", "application/json", bytes.NewReader(regBody))
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusConflict {
		return "", fmt.Errorf("register statut inattendu : %d", resp.StatusCode)
	}

	return login(client, baseURL, email, password)
}

func login(client *http.Client, baseURL, email, password string) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
	})
	resp, err := client.Post(baseURL+"/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("login échoué (statut %d)", resp.StatusCode)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.Token, nil
}

func sendOrder(client *http.Client, baseURL string, dropID int64, token string) (int, int64, error) {
	url := fmt.Sprintf("%s/drops/%d/orders", baseURL, dropID)
	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated {
		var body struct {
			ID int64 `json:"id"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return resp.StatusCode, body.ID, nil
	}
	return resp.StatusCode, 0, nil
}

func sendPay(client *http.Client, baseURL string, orderID int64, token string) (int, error) {
	url := fmt.Sprintf("%s/orders/%d/pay", baseURL, orderID)
	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func fetchStats(client *http.Client, baseURL string, dropID int64, sellerToken string) (*dropStats, error) {
	url := fmt.Sprintf("%s/drops/%d/stats", baseURL, dropID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+sellerToken)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /drops/%d/stats : statut %d", dropID, resp.StatusCode)
	}
	var st dropStats
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return nil, err
	}
	return &st, nil
}

func createBuyers(client *http.Client, baseURL string, count, workers int) []string {
	runID := time.Now().UnixNano()
	indices := make(chan int, count)
	for i := 1; i <= count; i++ {
		indices <- i
	}
	close(indices)

	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		tokens = make([]string, 0, count)
	)

	concurrency := workers
	if concurrency > 50 {
		concurrency = 50 // bcrypt côté serveur est coûteux en CPU
	}
	if concurrency > count {
		concurrency = count
	}

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range indices {
				email := fmt.Sprintf("rush_%d_%d@dropzone.test", runID, i)
				tok, err := registerAndLogin(client, baseURL, email, "secret123", "buyer")
				if err != nil {
					continue
				}
				mu.Lock()
				tokens = append(tokens, tok)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return tokens
}

func main() {
	baseURL := flag.String("url", "http://localhost:8080", "URL de l'API")
	dropID := flag.Int64("drop", 1, "ID du drop")
	buyers := flag.Int("buyers", 1000, "Nombre d'acheteurs (scénario rush)")
	workers := flag.Int("workers", 200, "Nombre de workers en parallèle")
	scenario := flag.String("scenario", "rush", "Scénario : rush ou single")
	sellerToken := flag.String("seller-token", "", "Token JWT du vendeur (optionnel, pour vérifier /stats)")
	sellerEmail := flag.String("seller-email", "", "Email du vendeur (optionnel, pour vérifier /stats)")
	sellerPassword := flag.String("seller-password", "", "Mot de passe du vendeur (optionnel)")
	flag.Parse()

	if *scenario != "rush" && *scenario != "single" {
		fmt.Println("Scénario inconnu : utilisez -scenario rush ou -scenario single")
		os.Exit(1)
	}

	client := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        *workers,
			MaxIdleConnsPerHost: *workers,
		},
	}

	// 1. Création des acheteurs JWT
	var requestTokens []string
	if *scenario == "single" {
		tokens := createBuyers(client, *baseURL, 1, 1)
		if len(tokens) == 0 {
			fmt.Println("Erreur : impossible de créer l'acheteur")
			os.Exit(1)
		}
		fmt.Println("1 acheteur créé (scénario single : 50 commandes simultanées)")
		for i := 0; i < 50; i++ {
			requestTokens = append(requestTokens, tokens[0])
		}
	} else {
		tokens := createBuyers(client, *baseURL, *buyers, *workers)
		if len(tokens) == 0 {
			fmt.Println("Erreur : aucun acheteur créé (l'API est-elle démarrée ?)")
			os.Exit(1)
		}
		fmt.Printf("%d acheteurs créés\n", len(tokens))
		requestTokens = tokens
	}

	// 2. Ruée simultanée
	jobs := make(chan string, len(requestTokens))
	for _, tok := range requestTokens {
		jobs <- tok
	}
	close(jobs)

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		created  int
		conflict int
		other    int
		toPay    []orderRef
	)

	start := make(chan struct{})
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for tok := range jobs {
				status, orderID, err := sendOrder(client, *baseURL, *dropID, tok)
				mu.Lock()
				if err != nil {
					other++
					mu.Unlock()
					continue
				}
				switch status {
				case http.StatusCreated:
					created++
					if orderID > 0 {
						toPay = append(toPay, orderRef{orderID: orderID, token: tok})
					}
				case http.StatusConflict:
					conflict++
				default:
					other++
				}
				mu.Unlock()
			}
		}()
	}

	close(start)
	wg.Wait()

	fmt.Printf("Ruée : %d commandes envoyées\n", len(requestTokens))
	fmt.Printf("  201 Created  : %d\n", created)
	fmt.Printf("  409 Conflict : %d\n", conflict)
	fmt.Printf("  autres       : %d\n", other)

	if *scenario == "single" {
		if created > 1 {
			fmt.Printf("ERREUR : règle 2 violée (%d commandes acceptées pour le même acheteur)\n", created)
			os.Exit(1)
		}
		fmt.Printf("Règle 2 respectée : %d <= 1\n", created)
	}

	// 3. Lancement des paiements asynchrones
	payLaunched := 0
	for _, ord := range toPay {
		if code, err := sendPay(client, *baseURL, ord.orderID, ord.token); err == nil && code == http.StatusAccepted {
			payLaunched++
		}
	}
	fmt.Printf("Paiements lancés : %d\n", payLaunched)

	// 4. Vérification de l'invariant via GET /drops/{id}/stats
	tok := *sellerToken
	if tok == "" && *sellerEmail != "" && *sellerPassword != "" {
		var err error
		tok, err = login(client, *baseURL, *sellerEmail, *sellerPassword)
		if err != nil {
			fmt.Printf("Impossible de connecter le vendeur pour /stats : %v\n", err)
			os.Exit(1)
		}
	}

	if tok != "" {
		time.Sleep(1500 * time.Millisecond) // laisse les workers terminer les paiements simulés
		stats, err := fetchStats(client, *baseURL, *dropID, tok)
		if err != nil {
			fmt.Printf("Erreur lors de la lecture des stats : %v\n", err)
			os.Exit(1)
		}
		active := stats.Reserved + stats.PaymentPending + stats.Paid
		fmt.Printf("Bilan du drop %d : stock %d · payées %d · refusées %d · restantes %d\n",
			*dropID, stats.Stock, stats.Paid, stats.PaymentFailed, stats.Remaining)

		if active > stats.Stock {
			fmt.Printf("SURVENTE DÉTECTÉE : %d > %d\n", active, stats.Stock)
			os.Exit(1)
		}
		fmt.Printf("Invariant respecté : %d <= %d\n", active, stats.Stock)
	}
}
