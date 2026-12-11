package model

import (
	"errors"
)

var (
	ErrNotFound           = errors.New("ressource introuvable")
	ErrForbidden          = errors.New("permission insuffisante")
  	ErrOutOfStock         = errors.New("stock épuisé")
  	ErrDropNotOpen        = errors.New("drop non ouvert")
 	ErrAlreadyOrdered     = errors.New("deja commandé")
   	ErrInvalidStatus      = errors.New("statut invalide")
	ErrEmailTaken	      = errors.New("email déjà utilisé")
	ErrInvalidCredentials = errors.New("identifiants invalides")
	ErrInvalidInput       = errors.New("entrée invalide")
	ErrAlreadyOpened      = errors.New("drop déjà ouvert")

)