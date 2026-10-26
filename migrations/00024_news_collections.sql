-- Immutable evidence snapshots and durable asynchronous multi-story discussion.
-- +goose Up
CREATE TABLE news_collections (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id text NOT NULL REFERENCES companies(id),
    user_role text NOT NULL,
    title text NOT NULL,
    story_ids bigint[] NOT NULL CHECK (cardinality(story_ids) BETWEEN 1 AND 100),
    snapshot jsonb NOT NULL,
    request_id text NOT NULL,
    request_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, company_id, user_role, request_id)
);
CREATE INDEX news_collections_owner_idx ON news_collections(user_id, company_id, user_role, updated_at DESC, id DESC);

CREATE TABLE collection_turns (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    collection_id bigint NOT NULL REFERENCES news_collections(id) ON DELETE CASCADE,
    question text NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','done','error')),
    response jsonb,
    sources jsonb,
    error text,
    run_id bigint REFERENCES agent_runs(id),
    request_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (collection_id, request_id)
);
CREATE UNIQUE INDEX collection_turns_pending_idx ON collection_turns(collection_id) WHERE status='pending';
CREATE INDEX collection_turns_order_idx ON collection_turns(collection_id,id);

-- +goose Down
DROP TABLE collection_turns;
DROP TABLE news_collections;
