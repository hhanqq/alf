-- +goose Up
CREATE TABLE subscription_emails (
    user_id bigint PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    address text NOT NULL CHECK (length(address) BETWEEN 3 AND 254),
    since timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE email_deliveries (
    user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    news_id bigint NOT NULL REFERENCES news ON DELETE CASCADE,
    retry_at timestamptz,
    attempts integer NOT NULL DEFAULT 1,
    PRIMARY KEY (user_id, news_id)
);

-- +goose Down
DROP TABLE email_deliveries;
DROP TABLE subscription_emails;
