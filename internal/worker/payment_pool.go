package worker

import(
	"time"
	"math/rand/v2"
	"context"
	"dropzone/internal/repository"
	"sync"
	"log"
)

type PaymentPool struct {
	repo      repository.OrderRepository
	paymentCh <-chan int64
	workers   int
	wg        sync.WaitGroup
}

func NewPaymentPool(repo repository.OrderRepository, paymentCh <-chan int64, workers int) *PaymentPool {
	return &PaymentPool{repo: repo, paymentCh: paymentCh, workers: workers}
}

func (p *PaymentPool) Start() {
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go p.runWorker(i + 1)
	}
}

func(p *PaymentPool) runWorker(id int){
	defer p.wg.Done()
	for orderID:= range p.paymentCh{
		time.Sleep(time.Duration(100+rand.IntN(400)) * time.Millisecond)
		succeeded:= rand.IntN(10) != 0 
		ctx, cancel:= context.WithTimeout(context.Background(), 5*time.Second)
		if err:=p.repo.CompletePayment(ctx, orderID, succeeded); err != nil{
			log.Printf("Order #%d: failed to complete payment: %v\n", orderID, err)
		}
		cancel()
	}
}
func (p *PaymentPool) Wait() {
	p.wg.Wait()
}
