package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MarkPaymentSucceeded atomically verifies the order's shop stock, decrements
// every line, then flips payment + order to succeeded/paid. On any shortage
// the transaction rolls back (no partial writes) and ErrInsufficientStock is
// returned; the payment stays pending. Concurrent payers serialize on the
// locked stock rows, so oversell is impossible (the CHECK is a backstop).
//
//nolint:funlen // Single atomic verify-decrement-flip transaction.
func (p *Postgres) MarkPaymentSucceeded(paymentID, providerPayment string) error {
	ctx := pgCtx()
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status, orderID, provider string
	err = tx.QueryRow(ctx,
		`SELECT status,order_id::text,provider FROM payments WHERE id=$1::uuid FOR UPDATE`,
		uuidOrNil(paymentID)).Scan(&status, &orderID, &provider)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		return err
	}
	if status == paymentStatusSucceeded {
		return tx.Commit(ctx) // idempotent: stock went down on first success
	}
	if status != paymentStatusPending {
		return ErrConflict
	}
	orderStatus, shopID, totalMinor, err := loadPaymentOrderTx(ctx, tx, orderID)
	if err != nil {
		return err
	}
	if orderStatus == orderStatusCancelled {
		return ErrConflict
	}
	// A conflicted order stays unpayable: retries are refused even if stock
	// recovered, only RecreateOrder spins a fresh order off the cart.
	if orderStatus == orderStatusUnpayable {
		return refuseUnpayableTx(ctx, tx, orderID, shopID)
	}
	err = decrementOrderStockTx(ctx, tx, orderID, shopID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(
		ctx,
		`UPDATE payments SET status=$2, provider_payment_id=$3 WHERE id=$1::uuid`,
		uuidOrNil(paymentID),
		paymentStatusSucceeded,
		providerPayment,
	)
	if err != nil {
		return err
	}
	_, err = tx.Exec(
		ctx,
		`UPDATE orders SET status=$2 WHERE id=$1::uuid`,
		uuidOrNil(orderID),
		orderStatusPaid,
	)
	if err != nil {
		return err
	}
	err = insertPaidOutboxTx(ctx, tx, orderID, paymentID, provider, totalMinor)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// loadPaymentOrderTx reads the order behind a payment for the success path.
// A missing order yields zero values and no error, matching the inline query
// it replaces (downstream checks treat "" status as payable).
func loadPaymentOrderTx(
	ctx context.Context, tx pgx.Tx, orderID string,
) (string, string, int64, error) {
	var orderStatus, shopID string
	var totalMinor int64
	err := tx.QueryRow(
		ctx,
		`SELECT status, COALESCE(shop_id::text,''), total_minor FROM orders WHERE id=$1::uuid FOR UPDATE`,
		uuidOrNil(orderID),
	).Scan(&orderStatus, &shopID, &totalMinor)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", "", 0, err
	}

	return orderStatus, shopID, totalMinor, nil
}

// refuseUnpayableTx re-reports the dead lines of a conflicted order.
func refuseUnpayableTx(ctx context.Context, tx pgx.Tx, orderID, shopID string) error {
	_, short, err := shortLinesTx(ctx, tx, orderID, shopID)
	if err != nil {
		return err
	}
	err = tx.Commit(ctx)
	if err != nil {
		return err
	}

	return &InsufficientStockError{Items: short}
}

// decrementOrderStockTx verifies the order's shop stock and decrements every
// line. A shortfall marks the order unpayable and names the dead lines; the
// payment stays pending so no money moves.
func decrementOrderStockTx(ctx context.Context, tx pgx.Tx, orderID, shopID string) error {
	if shopID == "" {
		return nil
	}
	needs, short, err := shortLinesTx(ctx, tx, orderID, shopID)
	if err != nil {
		return err
	}
	if len(short) > 0 {
		_, err := tx.Exec(
			ctx,
			`UPDATE orders SET status='unpayable' WHERE id=$1::uuid`,
			uuidOrNil(orderID),
		)
		if err != nil {
			return err
		}
		err = tx.Commit(ctx)
		if err != nil {
			return err
		}

		return &InsufficientStockError{Items: short}
	}
	for _, n := range needs {
		_, err := tx.Exec(
			ctx,
			`UPDATE product_stock SET qty = qty - $3 WHERE product_id=$1::uuid AND shop_id=$2::uuid`,
			uuidOrNil(n.productID),
			uuidOrNil(shopID),
			n.qty,
		)
		if err != nil {
			return err
		}
	}

	return nil
}

// MarkPaymentRefunded applies Memory's refund rules verbatim.
func (p *Postgres) MarkPaymentRefunded(paymentID string, amountMinor int64) error {
	ctx := pgCtx()
	var status string
	var amount int64
	err := p.pool.QueryRow(ctx, `SELECT status,amount_minor FROM payments WHERE id=$1::uuid`, uuidOrNil(paymentID)).
		Scan(&status, &amount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		return err
	}
	if status != paymentStatusSucceeded {
		return ErrConflict
	}
	next := paymentStatusPartiallyRefunded
	if amountMinor <= 0 || amountMinor >= amount {
		next = paymentStatusRefunded
	}
	res, err := p.pool.Exec(
		ctx,
		`UPDATE payments SET status=$2 WHERE id=$1::uuid AND status='succeeded'`,
		uuidOrNil(paymentID),
		next,
	)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrConflict
	}

	return nil
}

// CreatePayment is idempotent per order: repeats return the existing payment.
func (p *Postgres) CreatePayment(
	orderID string,
	amount int64,
	currency, provider string,
) (Payment, error) {
	ctx := pgCtx()
	var status string
	err := p.pool.QueryRow(ctx, `SELECT status FROM orders WHERE id=$1::uuid`, uuidOrNil(orderID)).
		Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Payment{}, ErrNotFound
		}

		return Payment{}, err
	}
	// A conflicted order stays unpayable: no charge for a failed attempt.
	if status == orderStatusUnpayable {
		return Payment{}, ErrUnpayable
	}
	existing, err := p.PaymentByOrder(orderID)
	if err == nil {
		return existing, nil
	}
	pay := Payment{
		ID: uuid.NewString(), OrderID: orderID, Provider: provider,
		Status: paymentStatusPending, AmountMinor: amount, Currency: currency,
		ProviderPayment: "", IdempotencyKey: uuid.NewString(), CreatedAt: time.Now().UTC(),
	}
	_, err = p.pool.Exec(
		ctx,
		`INSERT INTO payments(id,order_id,amount_minor,currency,status,provider,provider_payment_id,idempotency_key,created_at)
		 VALUES($1::uuid,$2::uuid,$3,$4,'pending',$5,'',$6,$7)
		 ON CONFLICT(order_id) DO NOTHING`,
		pay.ID,
		uuidOrNil(orderID),
		amount,
		currency,
		provider,
		pay.IdempotencyKey,
		pay.CreatedAt,
	)
	if err != nil {
		return Payment{}, err
	}
	existing, err = p.PaymentByOrder(orderID)
	if err == nil {
		if existing.ID != pay.ID {
			return existing, nil
		}
		pay = existing
	}
	// Status nudge is best-effort.
	_, _ = p.pool.Exec(
		ctx,
		`UPDATE orders SET status='payment_pending' WHERE id=$1::uuid AND status='created'`,
		uuidOrNil(orderID),
	)

	return pay, nil
}

func scanPayment(row pgx.Row) (Payment, error) {
	var pay Payment
	err := row.Scan(&pay.ID, &pay.OrderID, &pay.Provider, &pay.Status, &pay.AmountMinor,
		&pay.Currency, &pay.ProviderPayment, &pay.IdempotencyKey, &pay.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Payment{}, ErrNotFound
		}

		return Payment{}, err
	}

	return pay, nil
}

// PaymentByID fetches one payment.
func (p *Postgres) PaymentByID(id string) (Payment, error) {
	return scanPayment(p.pool.QueryRow(
		pgCtx(),
		`SELECT id::text,order_id::text,provider,status,amount_minor,currency,provider_payment_id,idempotency_key,created_at
		 FROM payments WHERE id=$1::uuid`,
		uuidOrNil(id),
	))
}

// PaymentByOrder fetches the payment for an order.
func (p *Postgres) PaymentByOrder(orderID string) (Payment, error) {
	return scanPayment(p.pool.QueryRow(
		pgCtx(),
		`SELECT id::text,order_id::text,provider,status,amount_minor,currency,provider_payment_id,idempotency_key,created_at
		 FROM payments WHERE order_id=$1::uuid`,
		uuidOrNil(orderID),
	))
}
