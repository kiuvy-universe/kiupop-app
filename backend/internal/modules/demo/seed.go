package demo

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DemoStoreSlug is a fictitious, published store so anyone can open a public
// storefront from the login («Solo quiero ver») without creating anything. It is
// seeded in every environment and has no owner and no admin credential.
const DemoStoreSlug = "tienda-demo"

// Fixed product ids so the profile can feature them and re-seeding updates in place.
const (
	rosasID     = "6b0d7c3e-0001-4a6e-9d5c-6b6f70700001"
	girasolesID = "6b0d7c3e-0002-4a6e-9d5c-6b6f70700002"
	tulipanesID = "6b0d7c3e-0003-4a6e-9d5c-6b6f70700003"
	bombonesID  = "6b0d7c3e-0004-4a6e-9d5c-6b6f70700004"
)

const demoTheme = `{"template":"bubblegum_pink","colors":{"text":"#2B1320","muted":"#7A4A60","accent":"#FF6FA5","primary":"#C2185B","surface":"#FFFFFF","secondary":"#FFD1E3","background":"#FFF5F9","on_primary":"#FFFFFF"},"typography":{"style":"modern","heading_weight":800,"scale":1},"radius":20,"spacing":"comfortable","card_style":"soft","button_style":"pill","hero":{"style":"gradient"},"sections":["hero","featured","catalog","delivery","contact"]}`

var demoProfile = fmt.Sprintf(`{"tagline":"Flores frescas que enamoran, pedidos por WhatsApp","category":"flores","featured":[%q,%q,%q],"delivery":{"modes":["delivery","pickup"],"zones":["San José","Heredia","Alajuela"],"notes":"Tienda de ejemplo: no se entregan pedidos."},"payments":{"checkout":"test","methods_to_coordinate":[],"real_payments_enabled":false},"instagram":"","facebook":"","cover_key":%q,"logo_key":%q}`,
	rosasID, girasolesID, tulipanesID, CoverKey, LogoKey)

// SeedStore creates or refreshes the demo store and its products (idempotent).
// It only ever touches the ownerless store with the demo slug: if a real owner
// holds that slug, nothing changes.
func SeedStore(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	var storeID string
	err = tx.QueryRow(ctx, `
INSERT INTO stores (slug, name, description, whatsapp_e164, status, template, theme, profile, published_version, published_at)
VALUES ($1, 'Floristería Demo KiuPop',
        'Ramos, arreglos y detalles para cada ocasión. Tienda de demostración con datos ficticios: así se ve una tienda hecha con Kiu.',
        '50600000000', 'published', 'bubblegum_pink', $2::jsonb, $3::jsonb, 1, now())
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name, description = EXCLUDED.description, status = 'published',
    template = EXCLUDED.template, theme = EXCLUDED.theme, profile = EXCLUDED.profile,
    published_version = GREATEST(stores.published_version, 1),
    published_at = coalesce(stores.published_at, now())
WHERE stores.owner_user_id IS NULL
RETURNING id::text`, DemoStoreSlug, demoTheme, demoProfile).Scan(&storeID)
	if errors.Is(err, pgx.ErrNoRows) { // the slug belongs to a real merchant: leave it alone
		return nil
	}
	if err != nil {
		return fmt.Errorf("upsert demo store: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO products (id, store_id, name, description, price_minor, image_key, available)
SELECT p.id::uuid, $1::uuid, p.name, p.description, p.price_minor, p.image_key, true FROM
  (VALUES ($2, 'Ramo de 12 rosas rojas', 'Doce rosas rojas de tallo largo envueltas en papel artesanal con lazo de satín. El clásico que nunca falla.', 1850000::bigint, $6),
          ($3, 'Girasoles de temporada', 'Cinco girasoles radiantes con follaje fresco. Alegría instantánea para cumpleaños y logros.', 1200000::bigint, $7),
          ($4, 'Ramo de tulipanes rosados', 'Tulipanes rosados recién cortados, suaves y elegantes. Ideales para decir «pensé en vos».', 2200000::bigint, $8),
          ($5, 'Bombones surtidos', 'Caja de bombones de chocolate con leche en formas variadas. El acompañante perfecto para tus flores.', 950000::bigint, $9)
  ) AS p(id, name, description, price_minor, image_key)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name, description = EXCLUDED.description, price_minor = EXCLUDED.price_minor,
    image_key = EXCLUDED.image_key, available = true, updated_at = now()
WHERE products.store_id = EXCLUDED.store_id`,
		storeID, rosasID, girasolesID, tulipanesID, bombonesID, rosasKey, girasolesKey, tulipanesKey, bombonesKey); err != nil {
		return fmt.Errorf("upsert demo products: %w", err)
	}
	// Earlier seeds had other fictitious products: keep only the current set.
	if _, err := tx.Exec(ctx, `DELETE FROM products WHERE store_id = $1::uuid AND id NOT IN ($2::uuid, $3::uuid, $4::uuid, $5::uuid)`,
		storeID, rosasID, girasolesID, tulipanesID, bombonesID); err != nil {
		return fmt.Errorf("prune demo products: %w", err)
	}
	return tx.Commit(ctx)
}
