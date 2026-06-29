package aggregate_test

import (
	"testing"
	"time"

	"github.com/cbs/core/internal/identity/aggregate"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/google/uuid"
)

func TestCreate_Individual_HappyPath(t *testing.T) {
	dob := time.Date(1990, 5, 15, 0, 0, 0, 0, time.UTC)
	c, err := aggregate.Create(aggregate.CreateCustomerParams{
		ID:          uuid.New(),
		CIFNumber:   "CIF-0000001",
		Type:        aggregate.CustomerTypeIndividual,
		FirstName:   "Emeka",
		LastName:    "Okonkwo",
		DateOfBirth: &dob,
		Nationality: "NGA",
	})

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if c.CIFNumber != "CIF-0000001" {
		t.Errorf("expected CIF-0000001, got %s", c.CIFNumber)
	}
	if c.Status != aggregate.CustomerActive {
		t.Errorf("expected ACTIVE, got %s", c.Status)
	}
	if c.KYCStatus != aggregate.KYCPending {
		t.Errorf("expected PENDING KYC, got %s", c.KYCStatus)
	}
	if c.KYCTier != 1 {
		t.Errorf("expected KYC tier 1, got %d", c.KYCTier)
	}
	if len(c.PendingEvents()) != 1 {
		t.Errorf("expected 1 pending event, got %d", len(c.PendingEvents()))
	}
	if c.PendingEvents()[0].EventType() != "CustomerCreated" {
		t.Errorf("expected CustomerCreated event, got %s", c.PendingEvents()[0].EventType())
	}
}

func TestCreate_Corporate_HappyPath(t *testing.T) {
	c, err := aggregate.Create(aggregate.CreateCustomerParams{
		ID:                 uuid.New(),
		CIFNumber:          "CIF-0000002",
		Type:               aggregate.CustomerTypeCorporate,
		CompanyName:        "Stellar Foods Ltd",
		RegistrationNumber: "RC-1234567",
		TaxID:              "TIN-987654321",
	})

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if c.CompanyName != "Stellar Foods Ltd" {
		t.Errorf("expected Stellar Foods Ltd, got %s", c.CompanyName)
	}
}

func TestCreate_Individual_MissingName_ReturnsValidationError(t *testing.T) {
	_, err := aggregate.Create(aggregate.CreateCustomerParams{
		ID:        uuid.New(),
		CIFNumber: "CIF-0000003",
		Type:      aggregate.CustomerTypeIndividual,
		FirstName: "", // missing
		LastName:  "", // missing
	})

	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	if !errors.IsCode(err, errors.CodeValidation) {
		t.Errorf("expected CodeValidation, got %v", err)
	}
}

func TestCreate_Corporate_MissingCompanyName_ReturnsValidationError(t *testing.T) {
	_, err := aggregate.Create(aggregate.CreateCustomerParams{
		ID:          uuid.New(),
		CIFNumber:   "CIF-0000004",
		Type:        aggregate.CustomerTypeCorporate,
		CompanyName: "", // missing
	})

	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	if !errors.IsCode(err, errors.CodeValidation) {
		t.Errorf("expected CodeValidation, got %v", err)
	}
}

func TestCreate_MissingID_ReturnsValidationError(t *testing.T) {
	_, err := aggregate.Create(aggregate.CreateCustomerParams{
		ID:        uuid.Nil, // missing
		CIFNumber: "CIF-0000005",
		Type:      aggregate.CustomerTypeIndividual,
		FirstName: "Emeka",
		LastName:  "Okonkwo",
	})

	if err == nil {
		t.Fatal("expected validation error for nil ID")
	}
}

func TestCreate_InvalidType_ReturnsValidationError(t *testing.T) {
	_, err := aggregate.Create(aggregate.CreateCustomerParams{
		ID:        uuid.New(),
		CIFNumber: "CIF-0000006",
		Type:      "INVALID_TYPE",
	})

	if err == nil {
		t.Fatal("expected validation error for invalid type")
	}
}

func TestUpdateKYCStatus_HappyPath(t *testing.T) {
	c, _ := aggregate.Create(aggregate.CreateCustomerParams{
		ID:        uuid.New(),
		CIFNumber: "CIF-0000007",
		Type:      aggregate.CustomerTypeIndividual,
		FirstName: "Ada",
		LastName:  "Obi",
	})
	c.ClearPendingEvents()

	err := c.UpdateKYCStatus(aggregate.KYCVerified, 2)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if c.KYCStatus != aggregate.KYCVerified {
		t.Errorf("expected VERIFIED, got %s", c.KYCStatus)
	}
	if c.KYCTier != 2 {
		t.Errorf("expected tier 2, got %d", c.KYCTier)
	}
	if len(c.PendingEvents()) != 1 {
		t.Errorf("expected 1 pending event, got %d", len(c.PendingEvents()))
	}
}

func TestUpdateKYCStatus_InvalidTier_ReturnsError(t *testing.T) {
	c, _ := aggregate.Create(aggregate.CreateCustomerParams{
		ID:        uuid.New(),
		CIFNumber: "CIF-0000008",
		Type:      aggregate.CustomerTypeIndividual,
		FirstName: "Tunde",
		LastName:  "Bakare",
	})

	err := c.UpdateKYCStatus(aggregate.KYCVerified, 5) // tier 5 is invalid
	if err == nil {
		t.Fatal("expected validation error for invalid tier")
	}
	if !errors.IsCode(err, errors.CodeValidation) {
		t.Errorf("expected CodeValidation, got %v", err)
	}
}

func TestFreeze_HappyPath(t *testing.T) {
	c, _ := aggregate.Create(aggregate.CreateCustomerParams{
		ID:        uuid.New(),
		CIFNumber: "CIF-0000009",
		Type:      aggregate.CustomerTypeIndividual,
		FirstName: "Ngozi",
		LastName:  "Eze",
	})
	c.ClearPendingEvents()

	err := c.Freeze("AML investigation")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if c.Status != aggregate.CustomerFrozen {
		t.Errorf("expected FROZEN, got %s", c.Status)
	}
}

func TestFreeze_AlreadyFrozen_ReturnsError(t *testing.T) {
	c, _ := aggregate.Create(aggregate.CreateCustomerParams{
		ID:        uuid.New(),
		CIFNumber: "CIF-0000010",
		Type:      aggregate.CustomerTypeIndividual,
		FirstName: "Chidi",
		LastName:  "Okeke",
	})
	c.Freeze("first freeze")

	err := c.Freeze("second freeze") // should fail
	if err == nil {
		t.Fatal("expected error when freezing already frozen customer")
	}
}

func TestVersionIncrements_OnEachEvent(t *testing.T) {
	c, _ := aggregate.Create(aggregate.CreateCustomerParams{
		ID:        uuid.New(),
		CIFNumber: "CIF-0000011",
		Type:      aggregate.CustomerTypeIndividual,
		FirstName: "Kemi",
		LastName:  "Adeyemi",
	})

	if c.Version() != 1 {
		t.Errorf("expected version 1 after creation, got %d", c.Version())
	}

	c.UpdateKYCStatus(aggregate.KYCVerified, 2)
	if c.Version() != 2 {
		t.Errorf("expected version 2 after KYC update, got %d", c.Version())
	}

	c.Freeze("test")
	if c.Version() != 3 {
		t.Errorf("expected version 3 after freeze, got %d", c.Version())
	}
}
