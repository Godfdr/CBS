// Package repository handles persistence for the accounts bounded context.
package repository

import (
	"context"
	"fmt"

	"github.com/cbs/core/pkg/postgres"
)

// AccountNumberGenerator generates unique, sequential 10-digit NUBAN-style account numbers.
// Uses a PostgreSQL sequence to guarantee no collisions under concurrent load.
type AccountNumberGenerator struct {
	db *postgres.Pool
}

func NewAccountNumberGenerator(db *postgres.Pool) *AccountNumberGenerator {
	return &AccountNumberGenerator{db: db}
}

// Next returns the next available account number, e.g. "2000000001".
func (g *AccountNumberGenerator) Next(ctx context.Context) (string, error) {
	var seq int64
	err := g.db.QueryRow(ctx, "SELECT nextval('accounts.account_number_sequence')").Scan(&seq)
	if err != nil {
		return "", fmt.Errorf("account number generator: nextval: %w", err)
	}
	return fmt.Sprintf("%010d", seq), nil
}
