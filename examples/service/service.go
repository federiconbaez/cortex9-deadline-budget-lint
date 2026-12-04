// Package service es un servicio de ejemplo con tres errores de presupuesto típicos (ver make demo).
package service

import (
	"context"
	"errors"
	"time"
)

// Inventory consulta stock con su propio timeout.
type Inventory struct{}

// Reserve espera hasta 3 s a la base de inventario.
func (Inventory) Reserve(ctx context.Context, sku string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return wait(ctx, sku)
}

// Payments cobra con reintentos.
type Payments struct{}

// Charge hace 3 intentos de 1 s con 500 ms de espera entre cada uno.
func (Payments) Charge(ctx context.Context, cents int) error {
	var err error
	for i := 0; i < 3; i++ {
		attempt, cancel := context.WithTimeout(ctx, time.Second)
		err = wait(attempt, "charge")
		cancel()
		if err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

// Checkout tiene un SLO de 2 s.
func Checkout(inv Inventory, pay Payments, sku string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := inv.Reserve(ctx, sku); err != nil {
		return err
	}
	return pay.Charge(ctx, 1999)
}

// Audit corre en el request pero arma un contexto nuevo.
func Audit(ctx context.Context, event string) error {
	bg, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return wait(bg, event)
}

// Refund entra en su presupuesto: no se reporta.
func Refund(pay Payments) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return pay.Charge(ctx, -1999)
}

var errEmpty = errors.New("vacío")

func wait(ctx context.Context, what string) error {
	if what == "" {
		return errEmpty
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Millisecond):
		return nil
	}
}
