package model

import (
	"time"
)

type Role string

const (
	RoleBuyer   Role = "buyer"
	RoleSeller  Role = "seller"
)


type User struct {
	ID 		int64 `json:"id"`
    Email 	string `json:"email"`
	PasswordHash string `json:"-"`
    Role 	Role `json:"role"`
    CreatedAt time.Time `json:"created_at"`
}
