create table if not exists users(
    id BIGSERIAL PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('buyer', 'seller')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

create table if not exists drops(
    id BIGSERIAL PRIMARY KEY,
    product TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    price_cents INTEGER NOT NULL CHECK (price_cents > 0),
    stock INTEGER NOT NULL CHECK (stock > 0),
    remaining_stock INTEGER NOT NULL CHECK (remaining_stock >= 0 AND remaining_stock <= stock),
    opens_at TIMESTAMPTZ NOT NULL,
    seller_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

create table if not exists orders(
    id BIGSERIAL PRIMARY KEY,
    drop_id BIGINT NOT NULL REFERENCES drops(id) ON DELETE CASCADE,
    buyer_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('reserved', 'payment_pending', 'paid', 'payment_failed', 'expired',  'cancelled')),
    reserved_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_active_unique ON orders (drop_id, buyer_id) WHERE status IN ('reserved',
      'payment_pending', 'paid');