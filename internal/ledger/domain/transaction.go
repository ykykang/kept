package domain

import "kept/internal/platform/kernel"

// Transaction types (itype) reserved by the system. Users may not
// create them; only the related contexts may record them.
const (
	ItypeLoan       = "Pinjaman"    // managed by the Lending context
	ItypeBuy        = "Beli saham"  // managed by the Investing context
	ItypeSell       = "Jual saham"  // managed by the Investing context
	ItypeAdjustment = "Penyesuaian" // account balance correction
)

// IsTrade: whether this itype comes from buying/selling stocks.
func IsTrade(itype string) bool { return itype == ItypeBuy || itype == ItypeSell }

// References is a specification: questions the outside world must answer
// so a transaction can be validated. The domain does not care where the answers come from
// (SQLite, memory, another context); the application layer supplies them.
type References interface {
	AccountExists(id string) bool
	CategoryExists(id string) bool
	AccountCurrency(id string) string
	ValidCurrency(code string) bool
	Convert(amount float64, from, to string) (float64, error)
	// ManagedByInvestments: this transaction was created by the stock feature so it must not
	// be edited manually.
	ManagedByInvestments(txID string) bool
}

// Transaction is a single movement of money: income, expense, or transfer.
type Transaction struct {
	ID     string
	Type   string
	Date   string
	Amount float64
	Acc    string
	To     string
	Cat    string
	Itype  string
	Note   string
	Rid    string // id of the recurring schedule that produced it
	// ToAmount: amount received by the destination account (cross-currency transfers only; 0 = same as Amount).
	ToAmount float64
	// OrigAmount/OrigCur: original amount when paid in a currency other than the account's.
	OrigAmount float64
	OrigCur    string
}

// validateMovement holds the rules shared by transactions and recurring transactions.
func validateMovement(ref References, typ string, amount float64, acc, to, cat *string) error {
	switch typ {
	case "income", "expense", "transfer":
	default:
		return kernel.Invalid("type must be income, expense, or transfer")
	}
	if !(amount > 0) {
		return kernel.Invalid("amount must be > 0")
	}
	if !ref.AccountExists(*acc) {
		return kernel.Invalid("source account not found")
	}
	if typ == "transfer" {
		if *to == "" || *to == *acc {
			return kernel.Invalid("transfer needs a destination account different from the source")
		}
		if !ref.AccountExists(*to) {
			return kernel.Invalid("destination account not found")
		}
	} else {
		*to = ""
	}
	if *cat != "" && !ref.CategoryExists(*cat) {
		return kernel.Invalid("category not found")
	}
	return nil
}

// Validate is for transactions created by the system or an import: every itype
// is accepted, but references and amounts are still checked.
func (t *Transaction) Validate(ref References) error {
	if !ValidDate(t.Date) {
		return kernel.Invalid("date must be in YYYY-MM-DD format")
	}
	if err := validateMovement(ref, t.Type, t.Amount, &t.Acc, &t.To, &t.Cat); err != nil {
		return err
	}
	return t.normalizeFx(ref)
}

// ValidateManual is for user input through the API: itypes reserved
// for Lending and Investing are rejected.
func (t *Transaction) ValidateManual(ref References) error {
	if t.Itype == ItypeLoan {
		return kernel.Invalid("type 'Pinjaman' is reserved for the Loans feature")
	}
	if IsTrade(t.Itype) || ref.ManagedByInvestments(t.ID) {
		return kernel.Invalid("stock transactions are managed in the Investments feature")
	}
	return t.Validate(ref)
}

// normalizeFx tidies the currency columns: a cross-currency transfer needs
// a received amount (filled from the rate when empty), and the original amount is stored only
// when it really differs from the account's currency.
func (t *Transaction) normalizeFx(ref References) error {
	if t.ToAmount < 0 || t.OrigAmount < 0 || t.ToAmount > 1e13 || t.OrigAmount > 1e13 {
		return kernel.Invalid("invalid quantity")
	}
	ac := ref.AccountCurrency(t.Acc)
	if t.OrigCur != "" && !ref.ValidCurrency(t.OrigCur) {
		return kernel.Invalid("unsupported currency")
	}
	if t.OrigCur == "" || t.OrigCur == ac || t.OrigAmount == 0 || t.Type == "transfer" {
		t.OrigCur, t.OrigAmount = "", 0
	}
	if t.Type != "transfer" {
		t.ToAmount = 0
		return nil
	}
	tc := ref.AccountCurrency(t.To)
	if tc == ac {
		t.ToAmount = 0
		return nil
	}
	if t.ToAmount == 0 {
		v, err := ref.Convert(t.Amount, ac, tc)
		if err != nil {
			return err
		}
		t.ToAmount = v
	}
	return nil
}

// ReceivedAmount: the amount credited to a transfer's destination account.
func (t Transaction) ReceivedAmount() float64 {
	if t.ToAmount > 0 {
		return t.ToAmount
	}
	return t.Amount
}

// ApplyTo adds this transaction's effect to the per-account balance map.
func (t Transaction) ApplyTo(bal map[string]float64) {
	switch t.Type {
	case "income":
		bal[t.Acc] += t.Amount
	case "expense":
		bal[t.Acc] -= t.Amount
	case "transfer":
		bal[t.Acc] -= t.Amount
		bal[t.To] += t.ReceivedAmount()
	}
}

// NewAdjustment creates a correction transaction so the account balance becomes target.
// Returns ok=false when the difference is below the rounding tolerance.
func NewAdjustment(id, acc, date, note string, current, target float64) (t Transaction, ok bool) {
	diff := target - current
	if diff > -0.005 && diff < 0.005 {
		return Transaction{}, false
	}
	t = Transaction{ID: id, Type: "income", Date: date, Acc: acc, Itype: ItypeAdjustment, Note: note}
	if diff < 0 {
		t.Type = "expense"
		diff = -diff
	}
	t.Amount = diff
	if t.Note == "" {
		t.Note = "Penyesuaian saldo"
	}
	return t, true
}
