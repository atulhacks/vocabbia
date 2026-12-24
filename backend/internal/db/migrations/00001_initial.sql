-- +goose Up
-- Vocabbia's database (PostgreSQL 18). This file is both the design and the first migration.
-- The job queue (River) adds its own river_* tables, see internal/db/migrate.go.
-- Units: 1 credit = 1 character of speech. Money is stored in the currency's smallest unit
-- (paise for INR, whole Stars for XTR), so no fractions are ever stored.

-- ───────────────────────── 1. People and workspaces ─────────────────────────
-- Sessions and sign-in links join this section in phase 2.
CREATE TABLE users (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  name           text NOT NULL,
  email          text NOT NULL,
  email_verified boolean NOT NULL DEFAULT false,
  image          text,
  role           text NOT NULL DEFAULT 'customer' CHECK (role IN ('customer','support','admin')),
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_uq ON users (lower(email));

-- A workspace owns voices, keys, credits and the subscription. One person gets one today;
-- teams can be added later without moving any data.
CREATE TABLE workspaces (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  name         text NOT NULL,
  status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active','suspended','deleted')),
  locale       text NOT NULL DEFAULT 'en',
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE workspace_members (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  role         text NOT NULL CHECK (role IN ('owner','member')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX workspace_members_user_ix ON workspace_members (user_id);

-- A Telegram person can use the bot with no email account: the bot creates the workspace.
CREATE TABLE telegram_accounts (
  telegram_user_id bigint PRIMARY KEY,
  workspace_id     uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  user_id          uuid REFERENCES users ON DELETE SET NULL,
  chat_id          bigint NOT NULL,
  language         text NOT NULL DEFAULT 'en',
  settings         jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(settings) = 'object'),
  blocked_at       timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX telegram_accounts_workspace_ix ON telegram_accounts (workspace_id);
CREATE INDEX telegram_accounts_user_ix ON telegram_accounts (user_id);

-- One-time codes that connect a website account to Telegram (valid 10 minutes).
CREATE TABLE link_codes (
  code_hash    bytea PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  expires_at   timestamptz NOT NULL,
  used_at      timestamptz
);
CREATE INDEX link_codes_workspace_ix ON link_codes (workspace_id);

-- ───────────────────────── 2. Plans, access and payments ─────────────────────────
CREATE TABLE plans (
  id                    text PRIMARY KEY,               -- 'starter', 'creator', 'studio'
  name                  text NOT NULL,
  monthly_credits       bigint NOT NULL CHECK (monthly_credits > 0),
  max_voices            integer NOT NULL CHECK (max_voices >= 0),
  max_chars_per_request integer NOT NULL CHECK (max_chars_per_request > 0),
  max_concurrency       integer NOT NULL CHECK (max_concurrency > 0),
  requests_per_minute   integer NOT NULL CHECK (requests_per_minute > 0),
  priority              integer NOT NULL,               -- lower runs first
  features              jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(features) = 'object'),
  is_active             boolean NOT NULL DEFAULT true
);

CREATE TABLE plan_prices (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  plan_id          text NOT NULL REFERENCES plans,
  provider         text NOT NULL CHECK (provider IN ('razorpay','telegram_stars')),
  currency         text NOT NULL CHECK (currency IN ('INR','XTR')),
  amount           bigint NOT NULL CHECK (amount > 0),
  provider_plan_id text,                                -- Razorpay plan id
  is_active        boolean NOT NULL DEFAULT true,
  CHECK ((provider = 'razorpay') = (currency = 'INR'))
);
CREATE UNIQUE INDEX plan_prices_active_uq ON plan_prices (plan_id, provider) WHERE is_active;

CREATE TABLE subscriptions (
  id                       uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id             uuid NOT NULL REFERENCES workspaces ON DELETE RESTRICT,
  plan_id                  text NOT NULL REFERENCES plans,
  provider                 text NOT NULL CHECK (provider IN ('razorpay','telegram_stars','access_code')),
  provider_subscription_id text,
  status                   text NOT NULL CHECK (status IN ('pending','active','past_due','cancelled','expired')),
  current_period_start     timestamptz,
  current_period_end       timestamptz,
  cancel_at_period_end     boolean NOT NULL DEFAULT false,
  created_at               timestamptz NOT NULL DEFAULT now(),
  updated_at               timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, provider_subscription_id)
);
CREATE INDEX subscriptions_workspace_ix ON subscriptions (workspace_id);
CREATE INDEX subscriptions_plan_ix ON subscriptions (plan_id);
-- The rule "one live subscription per workspace, whichever way it was paid" lives here.
CREATE UNIQUE INDEX subscriptions_one_live_uq ON subscriptions (workspace_id)
  WHERE status IN ('active','past_due');

CREATE TABLE payments (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id        uuid NOT NULL REFERENCES workspaces ON DELETE RESTRICT,
  subscription_id     uuid REFERENCES subscriptions ON DELETE RESTRICT,
  provider            text NOT NULL CHECK (provider IN ('razorpay','telegram_stars')),
  provider_payment_id text NOT NULL,
  currency            text NOT NULL,
  amount              bigint NOT NULL CHECK (amount > 0),
  status              text NOT NULL CHECK (status IN ('captured','failed','refunded')),
  created_at          timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, provider_payment_id)
);
CREATE INDEX payments_workspace_ix ON payments (workspace_id, created_at DESC);
CREATE INDEX payments_subscription_ix ON payments (subscription_id);

-- Every provider webhook is stored before it is handled. A repeat delivery hits the key.
CREATE TABLE payment_events (
  provider     text NOT NULL,
  event_id     text NOT NULL,
  type         text NOT NULL,
  payload      jsonb NOT NULL,
  received_at  timestamptz NOT NULL DEFAULT now(),
  processed_at timestamptz,
  error        text,
  PRIMARY KEY (provider, event_id)
);
CREATE INDEX payment_events_open_ix ON payment_events (received_at) WHERE processed_at IS NULL;

-- Access codes made by the admin API: hand one out and it unlocks a plan for N days.
CREATE TABLE access_codes (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  code_hash       bytea NOT NULL UNIQUE,
  code_hint       text NOT NULL,                        -- last 4 characters, for support
  plan_id         text NOT NULL REFERENCES plans,
  duration_days   integer NOT NULL CHECK (duration_days BETWEEN 1 AND 366),
  created_by      uuid NOT NULL REFERENCES users,
  redeemed_by     uuid REFERENCES workspaces,
  redeemed_at     timestamptz,
  expires_at      timestamptz,
  revoked_at      timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  CHECK ((redeemed_by IS NULL) = (redeemed_at IS NULL))
);
CREATE INDEX access_codes_plan_ix ON access_codes (plan_id);
CREATE INDEX access_codes_created_by_ix ON access_codes (created_by);
CREATE INDEX access_codes_redeemed_by_ix ON access_codes (redeemed_by);

-- API keys: only the hash is stored. The full key is shown once.
CREATE TABLE api_keys (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  created_by   uuid REFERENCES users ON DELETE SET NULL,
  name         text NOT NULL,
  key_hash     bytea NOT NULL UNIQUE,                   -- SHA-256 of a 256-bit random key
  key_hint     text NOT NULL,                           -- 'voc_live_…a1b2'
  scopes       text[] NOT NULL DEFAULT '{speech:write,voices:read}',
  credit_limit bigint CHECK (credit_limit > 0),         -- optional monthly cap for this key
  last_used_at timestamptz,
  expires_at   timestamptz,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_keys_workspace_ix ON api_keys (workspace_id) WHERE revoked_at IS NULL;
CREATE INDEX api_keys_created_by_ix ON api_keys (created_by);

-- ───────────────────────── 3. Credits ─────────────────────────
-- One row per workspace, locked for a moment whenever credits move.
CREATE TABLE credit_balances (
  workspace_id uuid PRIMARY KEY REFERENCES workspaces ON DELETE CASCADE,
  available    bigint NOT NULL DEFAULT 0 CHECK (available >= 0),
  reserved     bigint NOT NULL DEFAULT 0 CHECK (reserved >= 0),
  updated_at   timestamptz NOT NULL DEFAULT now()
) WITH (fillfactor = 90);

CREATE TABLE credit_reservations (
  id           uuid PRIMARY KEY,                        -- same id as the job it pays for
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  amount       bigint NOT NULL CHECK (amount > 0),
  used         bigint CHECK (used >= 0 AND used <= amount),
  period_end   timestamptz,                             -- period the credits came from
  status       text NOT NULL DEFAULT 'held' CHECK (status IN ('held','settled','released')),
  expires_at   timestamptz NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX credit_reservations_workspace_ix ON credit_reservations (workspace_id);
CREATE INDEX credit_reservations_stale_ix ON credit_reservations (expires_at) WHERE status = 'held';

-- Append-only history: why each credit came or went.
CREATE TABLE credit_ledger (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  workspace_id   uuid NOT NULL REFERENCES workspaces ON DELETE RESTRICT,
  delta          bigint NOT NULL CHECK (delta <> 0),
  reason         text NOT NULL CHECK (reason IN ('grant','usage','expiry','adjustment')),
  reference_type text NOT NULL,
  reference_id   text NOT NULL,
  created_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (reason, reference_type, reference_id)         -- the same event can never count twice
);
CREATE INDEX credit_ledger_workspace_ix ON credit_ledger (workspace_id, id DESC);

-- ───────────────────────── 4. Voices ─────────────────────────
CREATE TABLE assets (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  kind         text NOT NULL CHECK (kind IN ('voice_sample','consent','speech','transcribe_input','captions')),
  storage_key  text NOT NULL UNIQUE,
  content_type text NOT NULL,
  bytes        bigint NOT NULL CHECK (bytes >= 0),
  duration_ms  integer CHECK (duration_ms >= 0),
  delete_after timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX assets_workspace_ix ON assets (workspace_id);
CREATE INDEX assets_delete_ix ON assets (delete_after) WHERE delete_after IS NOT NULL;

CREATE TABLE voices (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid REFERENCES workspaces ON DELETE RESTRICT, -- NULL = Cartesia library voice
  provider          text NOT NULL DEFAULT 'cartesia',
  provider_voice_id text,                               -- set once the provider has created it
  kind              text NOT NULL CHECK (kind IN ('library','instant_clone','pro_clone','localized')),
  source_voice_id   uuid REFERENCES voices ON DELETE SET NULL,
  name              text NOT NULL,
  description       text NOT NULL DEFAULT '',
  language          text NOT NULL,
  tags              text[] NOT NULL DEFAULT '{}',
  status            text NOT NULL CHECK (status IN ('creating','ready','failed','deleting','deleted')),
  created_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz,
  UNIQUE (provider, provider_voice_id),
  CHECK ((kind = 'library') = (workspace_id IS NULL)),
  CHECK (status <> 'ready' OR provider_voice_id IS NOT NULL)
);
CREATE INDEX voices_workspace_ix ON voices (workspace_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX voices_library_ix ON voices (language, name) WHERE kind = 'library' AND deleted_at IS NULL;
CREATE INDEX voices_source_ix ON voices (source_voice_id);

CREATE TABLE voice_favourites (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  voice_id     uuid NOT NULL REFERENCES voices ON DELETE CASCADE,
  PRIMARY KEY (workspace_id, voice_id)
);
CREATE INDEX voice_favourites_voice_ix ON voice_favourites (voice_id);

-- Proof that the speaker agreed. A clone cannot start without one (checked in the clone step).
CREATE TABLE voice_consents (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  voice_id          uuid NOT NULL UNIQUE REFERENCES voices ON DELETE RESTRICT,
  speaker           text NOT NULL CHECK (speaker IN ('self','other_with_permission')),
  speaker_name      text NOT NULL,
  statement_version text NOT NULL,
  statement_text    text NOT NULL,
  consent_asset_id  uuid REFERENCES assets ON DELETE SET NULL, -- spoken consent recording
  accepted_via      text NOT NULL CHECK (accepted_via IN ('web','telegram','api')),
  accepted_ip       inet,
  accepted_at       timestamptz NOT NULL DEFAULT now(),
  revoked_at        timestamptz
);
CREATE INDEX voice_consents_asset_ix ON voice_consents (consent_asset_id);

CREATE TABLE pronunciation_dicts (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  provider_dict_id text UNIQUE,
  name             text NOT NULL,
  items            jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(items) = 'array'),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (workspace_id, name)
);

-- ───────────────────────── 5. Work ─────────────────────────
-- Every speech, transcription, clone or localization request is one job row.
CREATE TABLE jobs (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL REFERENCES workspaces ON DELETE RESTRICT,
  api_key_id       uuid REFERENCES api_keys ON DELETE SET NULL,
  kind             text NOT NULL CHECK (kind IN ('speech','transcription','clone','localize')),
  source           text NOT NULL CHECK (source IN ('web','telegram','api')),
  status           text NOT NULL DEFAULT 'queued'
                   CHECK (status IN ('queued','running','succeeded','failed','cancelled')),
  voice_id         uuid REFERENCES voices ON DELETE SET NULL,
  title            text NOT NULL DEFAULT '',
  input            jsonb NOT NULL,                      -- text and settings as requested
  result           jsonb,                               -- transcript, word timings, …
  output_asset_id  uuid REFERENCES assets ON DELETE SET NULL,
  credits_used     bigint CHECK (credits_used >= 0),
  error_code       text,
  idempotency_key  text,
  request_hash     bytea,                               -- same key + different body = 409
  created_at       timestamptz NOT NULL DEFAULT now(),
  started_at       timestamptz,
  finished_at      timestamptz,
  UNIQUE (workspace_id, idempotency_key)
);
CREATE INDEX jobs_history_ix ON jobs (workspace_id, created_at DESC, id DESC);
CREATE INDEX jobs_open_ix ON jobs (created_at) WHERE status IN ('queued','running');
CREATE INDEX jobs_voice_ix ON jobs (voice_id);
CREATE INDEX jobs_api_key_ix ON jobs (api_key_id);
CREATE INDEX jobs_output_asset_ix ON jobs (output_asset_id);

CREATE TABLE usage_daily (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  day          date NOT NULL,
  kind         text NOT NULL,
  source       text NOT NULL,
  jobs         integer NOT NULL DEFAULT 0,
  credits      bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (workspace_id, day, kind, source)
);

-- What Cartesia says we used, compared each day with what we billed.
CREATE TABLE provider_usage_daily (
  provider         text NOT NULL,
  day              date NOT NULL,
  provider_credits bigint NOT NULL,
  billed_credits   bigint NOT NULL,
  PRIMARY KEY (provider, day)
);

-- ───────────────────────── 6. Customer webhooks and admin ─────────────────────────
CREATE TABLE webhook_endpoints (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  url              text NOT NULL CHECK (url LIKE 'https://%'),
  secret_encrypted bytea NOT NULL,                      -- needed in clear to sign, so encrypted
  events           text[] NOT NULL,
  disabled_at      timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX webhook_endpoints_workspace_ix ON webhook_endpoints (workspace_id);

CREATE TABLE webhook_deliveries (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  endpoint_id     uuid NOT NULL REFERENCES webhook_endpoints ON DELETE CASCADE,
  event_type      text NOT NULL,
  payload         jsonb NOT NULL,
  attempts        integer NOT NULL DEFAULT 0,
  response_status integer,
  delivered_at    timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX webhook_deliveries_endpoint_ix ON webhook_deliveries (endpoint_id, created_at DESC);

CREATE TABLE abuse_reports (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  reporter_email text NOT NULL,
  details        text NOT NULL,
  voice_id       uuid REFERENCES voices ON DELETE SET NULL,
  status         text NOT NULL DEFAULT 'open' CHECK (status IN ('open','actioned','dismissed')),
  created_at     timestamptz NOT NULL DEFAULT now(),
  resolved_at    timestamptz
);
CREATE INDEX abuse_reports_open_ix ON abuse_reports (created_at) WHERE status = 'open';
CREATE INDEX abuse_reports_voice_ix ON abuse_reports (voice_id);

CREATE TABLE audit_log (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  actor_id    uuid REFERENCES users ON DELETE SET NULL,
  action      text NOT NULL,
  target_type text NOT NULL,
  target_id   text NOT NULL,
  details     jsonb NOT NULL DEFAULT '{}',
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_target_ix ON audit_log (target_type, target_id, id DESC);
CREATE INDEX audit_log_actor_ix ON audit_log (actor_id);

-- Background work leaves a mark here, so /readyz can tell whether the queue is moving.
CREATE TABLE heartbeats (
  name    text PRIMARY KEY,
  beat_at timestamptz NOT NULL
);

-- ───────────────────────── 7. Credit functions ─────────────────────────
-- Hold credits before calling Cartesia. The conditional UPDATE locks one row, so two requests
-- arriving together can never spend the same credits. Returns false if access is not active or
-- the balance is too low.
-- +goose StatementBegin
CREATE FUNCTION reserve_credits(p_id uuid, p_workspace uuid, p_amount bigint,
                                p_ttl interval DEFAULT '15 minutes')
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE v_end timestamptz;
BEGIN
  UPDATE credit_balances SET available = available - p_amount,
                             reserved = reserved + p_amount, updated_at = now()
   WHERE workspace_id = p_workspace AND available >= p_amount;
  IF NOT FOUND THEN RETURN false; END IF;

  -- Read after taking the lock, so a renewal that just finished is seen.
  SELECT s.current_period_end INTO v_end
    FROM subscriptions s JOIN workspaces w ON w.id = s.workspace_id
   WHERE s.workspace_id = p_workspace AND s.status = 'active'
     AND s.current_period_end > now() AND w.status = 'active';
  IF NOT FOUND THEN
    UPDATE credit_balances SET available = available + p_amount,
                               reserved = reserved - p_amount
     WHERE workspace_id = p_workspace;
    RETURN false;
  END IF;

  INSERT INTO credit_reservations (id, workspace_id, amount, period_end, expires_at)
  VALUES (p_id, p_workspace, p_amount, v_end, now() + p_ttl);
  RETURN true;
END $$;
-- +goose StatementEnd

-- Finish a hold. p_used = 0 gives everything back (failed job). Safe to call twice.
-- +goose StatementBegin
CREATE FUNCTION settle_credits(p_id uuid, p_used bigint)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE r credit_reservations; v_ws uuid; v_unused bigint; v_current timestamptz;
BEGIN
  -- Lock order is always balance first, then reservation, in every function.
  SELECT workspace_id INTO v_ws FROM credit_reservations WHERE id = p_id;
  PERFORM 1 FROM credit_balances WHERE workspace_id = v_ws FOR UPDATE;
  SELECT * INTO r FROM credit_reservations WHERE id = p_id AND status = 'held' FOR UPDATE;
  IF NOT FOUND THEN RETURN false; END IF;
  IF p_used < 0 OR p_used > r.amount THEN
    RAISE EXCEPTION 'used % is outside the reserved amount %', p_used, r.amount;
  END IF;

  v_unused := r.amount - p_used;
  SELECT current_period_end INTO v_current FROM subscriptions
   WHERE workspace_id = r.workspace_id AND status IN ('active','past_due');

  UPDATE credit_reservations
     SET status = CASE WHEN p_used = 0 THEN 'released' ELSE 'settled' END, used = p_used
   WHERE id = p_id;
  IF p_used > 0 THEN
    INSERT INTO credit_ledger (workspace_id, delta, reason, reference_type, reference_id)
    VALUES (r.workspace_id, -p_used, 'usage', 'job', p_id::text);
  END IF;

  IF v_current IS NOT DISTINCT FROM r.period_end THEN
    UPDATE credit_balances SET reserved = reserved - r.amount,
                               available = available + v_unused, updated_at = now()
     WHERE workspace_id = r.workspace_id;
  ELSE
    -- The plan renewed while the job ran: last month's unused credits expire.
    UPDATE credit_balances SET reserved = reserved - r.amount, updated_at = now()
     WHERE workspace_id = r.workspace_id;
    IF v_unused > 0 THEN
      INSERT INTO credit_ledger (workspace_id, delta, reason, reference_type, reference_id)
      VALUES (r.workspace_id, -v_unused, 'expiry', 'reservation', p_id::text);
    END IF;
  END IF;
  RETURN true;
END $$;
-- +goose StatementEnd

-- Start a paid period: unused credits expire, the new allowance lands. p_reference is the
-- payment (or access code) id, so a webhook delivered twice changes nothing.
-- +goose StatementBegin
CREATE FUNCTION start_period(p_subscription uuid, p_start timestamptz, p_end timestamptz,
                             p_reference text)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE v_ws uuid; v_credits bigint; v_left bigint;
BEGIN
  SELECT s.workspace_id, p.monthly_credits INTO STRICT v_ws, v_credits
    FROM subscriptions s JOIN plans p ON p.id = s.plan_id WHERE s.id = p_subscription;
  INSERT INTO credit_balances (workspace_id) VALUES (v_ws) ON CONFLICT DO NOTHING;
  SELECT available INTO v_left FROM credit_balances WHERE workspace_id = v_ws FOR UPDATE;

  INSERT INTO credit_ledger (workspace_id, delta, reason, reference_type, reference_id)
  VALUES (v_ws, v_credits, 'grant', 'period', p_reference)
  ON CONFLICT (reason, reference_type, reference_id) DO NOTHING;
  IF NOT FOUND THEN RETURN false; END IF;

  IF v_left > 0 THEN
    INSERT INTO credit_ledger (workspace_id, delta, reason, reference_type, reference_id)
    VALUES (v_ws, -v_left, 'expiry', 'period', p_reference);
  END IF;
  UPDATE credit_balances SET available = v_credits, updated_at = now() WHERE workspace_id = v_ws;
  UPDATE subscriptions SET status = 'active', current_period_start = p_start,
                           current_period_end = p_end, updated_at = now()
   WHERE id = p_subscription;
  RETURN true;
END $$;
-- +goose StatementEnd
