package service

import (
	"context"
	"strings"
	"time"

	"dropzone/internal/model"
	"dropzone/internal/repository"
)

const maxPageLimit = 100

type DropService struct {
	repo repository.DropRepository
}

func NewDropService(repo repository.DropRepository) *DropService {
	return &DropService{repo: repo}
}

// CreateDropInput : ce que le vendeur envoie pour créer un drop.
type CreateDropInput struct {
	Product     string
	Description string
	PriceCents  int64
	Stock       int
	OpensAt     time.Time
}

// UpdateDropInput : PATCH = mise à jour partielle.
// Un pointeur nil veut dire "champ non envoyé → on ne le change pas".
type UpdateDropInput struct {
	Product     *string
	Description *string
	PriceCents  *int64
	Stock       *int
	OpensAt     *time.Time
}

// ---------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------

func validateDrop(d *model.Drop, now time.Time) error {
	d.Product = strings.TrimSpace(d.Product)
	if d.Product == "" || len(d.Product) > 200 {
		return model.ErrInvalidInput
	}
	if d.PriceCents <= 0 {
		return model.ErrInvalidInput
	}
	if d.Stock <= 0 {
		return model.ErrInvalidInput
	}
	if !d.OpensAt.After(now) { // un drop doit ouvrir dans le futur
		return model.ErrInvalidInput
	}
	return nil
}

// ---------------------------------------------------------------------
// Lecture (public)
// ---------------------------------------------------------------------

func (s *DropService) GetByID(ctx context.Context, id int64) (*model.Drop, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *DropService) List(ctx context.Context, status model.DropStatus, page, limit int) ([]model.Drop, error) {
	switch status {
	case "", model.DropStatusUpcoming, model.DropStatusLive, model.DropStatusSoldOut, model.DropStatusClosed:
		// statut connu (ou vide = pas de filtre)
	default:
		return nil, model.ErrInvalidInput
	}
	if page < 1 || limit < 1 || limit > maxPageLimit {
		return nil, model.ErrInvalidInput
	}

	offset := (page - 1) * limit
	return s.repo.List(ctx, status, offset, limit)
}

// ---------------------------------------------------------------------
// Écriture (vendeur)
// ---------------------------------------------------------------------

func (s *DropService) Create(ctx context.Context, sellerID int64, in CreateDropInput) (*model.Drop, error) {
	drop := &model.Drop{
		Product:        in.Product,
		Description:    in.Description,
		PriceCents:     in.PriceCents,
		Stock:          in.Stock,
		RemainingStock: in.Stock, // rien n'est encore vendu
		OpensAt:        in.OpensAt,
		SellerID:       sellerID, // vient du JWT, jamais du body
	}
	if err := validateDrop(drop, time.Now()); err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, drop)
}

func (s *DropService) Update(ctx context.Context, id, sellerID int64, in UpdateDropInput) (*model.Drop, error) {
	drop, err := s.ownedDropBeforeOpening(ctx, id, sellerID)
	if err != nil {
		return nil, err
	}

	// on n'applique que les champs envoyés
	if in.Product != nil {
		drop.Product = *in.Product
	}
	if in.Description != nil {
		drop.Description = *in.Description
	}
	if in.PriceCents != nil {
		drop.PriceCents = *in.PriceCents
	}
	if in.Stock != nil {
		drop.Stock = *in.Stock
		drop.RemainingStock = *in.Stock // avant l'ouverture, aucune commande possible
	}
	if in.OpensAt != nil {
		drop.OpensAt = *in.OpensAt
	}

	if err := validateDrop(drop, time.Now()); err != nil {
		return nil, err
	}
	return s.repo.Update(ctx, drop)
}

func (s *DropService) Delete(ctx context.Context, id, sellerID int64) error {
	if _, err := s.ownedDropBeforeOpening(ctx, id, sellerID); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

func (s *DropService) GetStats(ctx context.Context, id, sellerID int64) (*model.DropStats, error) {
	drop, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if drop.SellerID != sellerID {
		return nil, model.ErrForbidden
	}
	return s.repo.GetStats(ctx, id)
}

// ownedDropBeforeOpening applique les 3 vérifications communes à PATCH et DELETE,
// dans l'ordre des codes HTTP : 404 → 403 → 409.
func (s *DropService) ownedDropBeforeOpening(ctx context.Context, id, sellerID int64) (*model.Drop, error) {
	drop, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err // ErrNotFound → 404
	}
	if drop.SellerID != sellerID {
		return nil, model.ErrForbidden // 403 : ce n'est pas son drop
	}
	if !time.Now().Before(drop.OpensAt) {
		return nil, model.ErrAlreadyOpened // 409 : trop tard
	}
	return drop, nil
}
