CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE IF NOT EXISTS users (
    name              text PRIMARY KEY,
    email             text NOT NULL UNIQUE,
    full_name         text NOT NULL DEFAULT '',
    enabled           boolean NOT NULL DEFAULT true,
    roles             text[] NOT NULL DEFAULT '{}',
    telegram_user_id  text,
    telegram_chat_id  text,
    synced_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS users_roles_gin ON users USING gin (roles);

CREATE TABLE IF NOT EXISTS access_services (
    code        text PRIMARY KEY,
    name        text NOT NULL,
    category    text NOT NULL DEFAULT '',
    active      boolean NOT NULL DEFAULT true,
    synced_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS access_requests (
    id                    text PRIMARY KEY,
    request_id            text NOT NULL UNIQUE,
    employee              text NOT NULL,
    employee_name         text NOT NULL DEFAULT '',
    requester             text NOT NULL,
    requester_name        text NOT NULL DEFAULT '',
    approver              text NOT NULL,
    approver_name         text NOT NULL DEFAULT '',
    reason                text NOT NULL DEFAULT '',
    start_date            date NOT NULL,
    end_date              date NOT NULL,
    status                text NOT NULL CHECK (status IN ('Draft', 'Pending', 'Approved', 'Rejected')),
    created_at            timestamptz NOT NULL,
    approved_at           timestamptz,
    rejected_at           timestamptz,
    decision_comment      text NOT NULL DEFAULT '',
    decision_by           text NOT NULL DEFAULT '',
    decision_source       text NOT NULL DEFAULT '',
    telegram_message_id   text NOT NULL DEFAULT '',
    telegram_chat_id      text NOT NULL DEFAULT '',
    approver_telegram_id  text NOT NULL DEFAULT '',
    notification_sent_at  timestamptz,
    history               jsonb NOT NULL DEFAULT '[]'::jsonb,
    erp_updated_at        timestamptz NOT NULL DEFAULT now(),
    synced_at             timestamptz NOT NULL DEFAULT now(),
    last_event_status     text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS access_requests_status_created_idx ON access_requests (status, created_at DESC);
CREATE INDEX IF NOT EXISTS access_requests_approver_idx ON access_requests (approver, created_at DESC);
CREATE INDEX IF NOT EXISTS access_requests_requester_idx ON access_requests (requester, created_at DESC);
CREATE INDEX IF NOT EXISTS access_requests_employee_idx ON access_requests (employee);
CREATE INDEX IF NOT EXISTS access_requests_created_idx ON access_requests (created_at DESC);
CREATE INDEX IF NOT EXISTS access_requests_request_id_trgm ON access_requests USING gin (request_id gin_trgm_ops);
CREATE INDEX IF NOT EXISTS access_requests_reason_trgm ON access_requests USING gin (reason gin_trgm_ops);
CREATE INDEX IF NOT EXISTS access_requests_employee_name_trgm ON access_requests USING gin (employee_name gin_trgm_ops);

CREATE TABLE IF NOT EXISTS access_request_services (
    request_id    text NOT NULL REFERENCES access_requests(id) ON DELETE CASCADE,
    service_code  text NOT NULL,
    service_name  text NOT NULL DEFAULT '',
    PRIMARY KEY (request_id, service_code)
);
CREATE INDEX IF NOT EXISTS access_request_services_code_idx ON access_request_services (service_code);

CREATE TABLE IF NOT EXISTS request_events (
    id          bigserial PRIMARY KEY,
    request_id  text NOT NULL,
    event_type  text NOT NULL,
    actor       text NOT NULL DEFAULT '',
    source      text NOT NULL DEFAULT '',
    comment     text NOT NULL DEFAULT '',
    payload     jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS request_events_request_idx ON request_events (request_id, created_at DESC);

CREATE TABLE IF NOT EXISTS integration_events (
    id            uuid PRIMARY KEY,
    source        text NOT NULL,
    event_type    text NOT NULL,
    external_id   text NOT NULL DEFAULT '',
    payload_hash  text NOT NULL UNIQUE,
    payload       jsonb NOT NULL,
    status        text NOT NULL DEFAULT 'received' CHECK (status IN ('received', 'processed', 'ignored', 'failed')),
    attempts      int NOT NULL DEFAULT 0,
    last_error    text NOT NULL DEFAULT '',
    received_at   timestamptz NOT NULL DEFAULT now(),
    processed_at  timestamptz
);
CREATE INDEX IF NOT EXISTS integration_events_status_idx ON integration_events (status, received_at);

CREATE TABLE IF NOT EXISTS notification_attempts (
    id          uuid PRIMARY KEY,
    request_id  text NOT NULL,
    kind        text NOT NULL,
    recipient   text NOT NULL,
    status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'skipped')),
    attempts    int NOT NULL DEFAULT 0,
    last_error  text NOT NULL DEFAULT '',
    payload     jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now(),
    sent_at     timestamptz,
    UNIQUE (request_id, kind, recipient)
);
CREATE INDEX IF NOT EXISTS notification_attempts_pending_idx ON notification_attempts (status, created_at);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    scope         text NOT NULL,
    key           text NOT NULL,
    request_hash  text NOT NULL,
    status        text NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'completed', 'failed')),
    response      jsonb,
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL DEFAULT now() + interval '24 hours',
    PRIMARY KEY (scope, key)
);
CREATE INDEX IF NOT EXISTS idempotency_keys_expiry_idx ON idempotency_keys (expires_at);

CREATE TABLE IF NOT EXISTS outbox_events (
    id              uuid PRIMARY KEY,
    aggregate_type  text NOT NULL,
    aggregate_id    text NOT NULL,
    event_type      text NOT NULL,
    dedupe_key      text NOT NULL UNIQUE,
    payload         jsonb NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    published_at    timestamptz,
    attempts        int NOT NULL DEFAULT 0,
    last_error      text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS outbox_events_unpublished_idx ON outbox_events (created_at) WHERE published_at IS NULL;

CREATE TABLE IF NOT EXISTS decision_intents (
    id                    uuid PRIMARY KEY,
    request_id            text NOT NULL,
    decision              text NOT NULL CHECK (decision IN ('approve', 'reject')),
    approver              text NOT NULL,
    telegram_user_id      text NOT NULL,
    telegram_message_id   text NOT NULL DEFAULT '',
    telegram_chat_id      text NOT NULL DEFAULT '',
    callback_id           text NOT NULL UNIQUE,
    comment               text NOT NULL DEFAULT '',
    status                text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'applied', 'failed')),
    attempts              int NOT NULL DEFAULT 0,
    next_attempt_at       timestamptz NOT NULL DEFAULT now(),
    last_error            text NOT NULL DEFAULT '',
    payload               jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS decision_intents_pending_idx ON decision_intents (status, next_attempt_at);
