// Package repository handles persistence for the identity bounded context.
package repository

import (
	"context"
	"fmt"

	"github.com/cbs/core/pkg/postgres"
)

// CIFGenerator generates unique, sequential CIF numbers.
// Uses a PostgreSQL sequence to guarantee no collisions under concurrent load.
type CIFGenerator struct {
	db *postgres.Pool
}

func NewCIFGenerator(db *postgres.Pool) *CIFGenerator {
	return &CIFGenerator{db: db}
}

// Next returns the next available CIF number in the format "CIF-0000001".
func (g *CIFGenerator) Next(ctx context.Context) (string, error) {
	var seq int64
	err := g.db.QueryRow(ctx, "SELECT nextval('identity.cif_sequence')").Scan(&seq)
	if err != nil {
		return "", fmt.Errorf("cif generator: nextval: %w", err)
	}
	return fmt.Sprintf("CIF-%07d", seq), nil
}
