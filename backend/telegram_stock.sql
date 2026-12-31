-- The two sets of credentials stay independent. Sharing only changes the lookup.
create table if not exists telegram_preferences (
  admin_id text primary key references admin_users(id) on delete cascade,
  source text not null default '' check (source in ('','pos','booking')),
  pos_token text not null default '',
  pos_fingerprint text not null default '',
  pos_chat text not null default '',
  booking_enabled boolean not null default true,
  pos_enabled boolean not null default false,
  watch_primary boolean not null default true,
  watch_secondary boolean not null default false,
  revision bigint not null default 0
);
alter table telegram_preferences
  add column if not exists booking_pending boolean not null default true,
  add column if not exists booking_auto_approved boolean not null default true,
  add column if not exists booking_auto_rejected boolean not null default true,
  add column if not exists booking_admin_approved boolean not null default false,
  add column if not exists booking_admin_rejected boolean not null default false;
create unique index if not exists telegram_preferences_bot on telegram_preferences(pos_fingerprint) where pos_fingerprint <> '';

create or replace view booking_telegram_delivery as
select b.admin_id, b.telegram_webhook_id, b.telegram_secret_hash,
  case when t.source='pos' then t.pos_token else b.telegram_bot_token end telegram_bot_token,
  case when t.source='pos' then t.pos_chat else b.telegram_chat_id end telegram_chat_id
from booking_settings b left join telegram_preferences t using(admin_id)
where coalesce(t.booking_enabled,true);

-- The outbox participates in the stock transaction. No network requests on the sale path.
create table if not exists pos_telegram_outbox (
  id bigserial primary key,
  admin_id text not null references admin_users(id) on delete cascade,
  product_id text not null default '',
  location text not null check(location in ('primary','secondary','both')),
  transaction_id bigint not null default txid_current(),
  before_qty integer,
  after_qty integer,
  attempts integer not null default 0,
  due_at timestamptz not null default now(),
  unique(admin_id,transaction_id,product_id,location)
);
alter table pos_telegram_outbox add column if not exists summary_text text not null default '';
create index if not exists pos_telegram_order on pos_telegram_outbox(admin_id,id);
create index if not exists pos_telegram_due on pos_telegram_outbox(due_at,id);

create or replace function enqueue_pos_stock_alert() returns trigger language plpgsql as $$
declare prefs telegram_preferences%rowtype;
begin
  if not new.active or not new.track_stock or new.deleted_at is not null then return new; end if;
  select * into prefs from telegram_preferences where admin_id=new.admin_id and pos_enabled;
  if not found then return new; end if;
  -- A replenishment invalidates any delayed low-stock or empty alert for that location.
  if new.stock_quantity>old.stock_quantity or new.secondary_stock_quantity>old.secondary_stock_quantity then
    delete from pos_telegram_outbox where admin_id=new.admin_id and product_id=new.id and transaction_id<>txid_current()
      and ((location='primary' and new.stock_quantity>old.stock_quantity) or
           (location='secondary' and new.secondary_stock_quantity>old.secondary_stock_quantity));
  end if;
  -- Preserve the first and last balance even if a bill is released and reserved again.
  insert into pos_telegram_outbox(admin_id,product_id,location,before_qty,after_qty)
  select new.admin_id,new.id,s.loc,s.prev,s.qty from (values
      ('primary',old.stock_quantity,new.stock_quantity,prefs.watch_primary),
      ('secondary',old.secondary_stock_quantity,new.secondary_stock_quantity,prefs.watch_secondary)
  ) as s(loc,prev,qty,watched)
  where s.watched and s.prev<>s.qty and least(s.prev,s.qty)<=new.low_stock_threshold
    and (s.prev>new.low_stock_threshold or s.qty=0 or s.prev<s.qty or exists(
      select 1 from pos_telegram_outbox where admin_id=new.admin_id and transaction_id=txid_current()
      and product_id=new.id and location=s.loc))
    and (s.loc='primary' or exists(select 1 from pos_settings where admin_id=new.admin_id and secondary_stock_enabled))
  on conflict (admin_id,transaction_id,product_id,location) do update set after_qty=excluded.after_qty;
  return new;
end $$;
create or replace trigger pos_product_stock_alert after update of stock_quantity,secondary_stock_quantity
on pos_products for each row when (old.stock_quantity<>new.stock_quantity or old.secondary_stock_quantity<>new.secondary_stock_quantity)
execute function enqueue_pos_stock_alert();
