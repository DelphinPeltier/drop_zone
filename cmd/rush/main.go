package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"net/http"
	"strconv"
	"time"
	"sync"
)

func sendOrder(client *http.Client, baseURL string, dropID, buyerID int64) (int, int64, error) {
	url := fmt.Sprintf("%s/drops/%d/orders", baseURL, dropID)
	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return 0,0,err
	}
	req.Header.Set("X-Buyer-ID", strconv.FormatInt(buyerID, 10))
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

func sendPay(client *http.Client, baseURL string, orderID, buyerID int64) (int, error) {
	url := fmt.Sprintf("%s/orders/%d/pay", baseURL, orderID)
	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Buyer-ID", strconv.FormatInt(buyerID, 10))
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	return resp.StatusCode, nil
}


func runRush(client *http.Client, baseURL string, dropID int64, nbBuyers, workers int, scenario string) {
	var totalRequests int
	if scenario == "single" {
        totalRequests = 50
    } else {
		totalRequests = nbBuyers
	}
	jobs := make(chan int64, totalRequests)
	switch scenario{
		case "rush":
			for i := int64(1); i <= int64(totalRequests); i++{
				jobs <- i
			}
			close(jobs)
		case "single":
			for i := int64(1); i <= int64(totalRequests); i++{
				jobs <- 1
			}
			close(jobs)
		default:
			fmt.Println("Scénario inconnu single/rush")
			os.Exit(1)	
	}
	var mu sync.Mutex
	var wg sync.WaitGroup

	var created, conflict, other int
	type orderRef struct {
		orderID int64
		buyerID int64 
	}
	var toPay []orderRef

	for w := 0; w < workers; w++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            for buyerID := range jobs {
                status, orderID, err := sendOrder(client, baseURL, dropID, buyerID)
				if err != nil {
				    mu.Lock()
                    other++
                    mu.Unlock()
                    continue
				}	
                mu.Lock()
                switch status {
                case http.StatusCreated:
                    created++
                    if orderID > 0 {
                        toPay = append(toPay, orderRef{orderID, buyerID})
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
	wg.Wait()
	if scenario == "single" && created > 1{
		fmt.Println("ERREUR : règle 2 violée (plus d'une commande pour le même acheteur)")
		os.Exit(1)
	}
	fmt.Printf("Created : %d\n", created)
	fmt.Printf("Conflict : %d\n", conflict)
	fmt.Printf("Other : %d\n", other)

	for _, order := range toPay {
		sendPay(client, baseURL, order.orderID, order.buyerID)
	}

}

func main() {
	baseURL := flag.String("url", "http://localhost:8080", "URL de l'API")
    dropID := flag.Int64("drop", 1, "ID du drop")
    buyers := flag.Int("buyers", 1000, "Nombre d'acheteurs")
    workers := flag.Int("workers", 200, "Nombre de workers en parallèle")
    scenario := flag.String("scenario", "rush", "Scénario : rush ou single")
    flag.Parse()

	client := &http.Client{
        Timeout: 10 * time.Second,
        Transport: &http.Transport{
            MaxIdleConns:        *workers,
            MaxIdleConnsPerHost: *workers,
        },
    }
	runRush(client, *baseURL, *dropID, *buyers, *workers, *scenario)
}