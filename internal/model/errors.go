package model

import (
	"errors"
)

var (
	ErrNotFound        = errors.New("ressource introuvable")
	ErrForbidden       = errors.New("permission insuffisante")
  	ErrOutOfStock      = errors.New("stock épuisé")
  	ErrDropNotOpen     = errors.New("drop non ouvert")
 	ErrAlreadyOrdered  = errors.New("deja commandé")
   	ErrInvalidStatus   = errors.New("statut invalide")
)