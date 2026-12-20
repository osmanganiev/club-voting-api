CREATE TABLE votings (
    id          BIGSERIAL PRIMARY KEY,
    title       VARCHAR(100) NOT NULL,
    description VARCHAR(500) NOT NULL DEFAULT '',
    ends_at     TIMESTAMPTZ  NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE TABLE options (
    id        BIGSERIAL PRIMARY KEY,
    voting_id BIGINT       NOT NULL REFERENCES votings (id) ON DELETE CASCADE,
    title     VARCHAR(100) NOT NULL,
    UNIQUE (voting_id, title)
);

CREATE TABLE votes (
    id         BIGSERIAL PRIMARY KEY,
    voting_id  BIGINT      NOT NULL REFERENCES votings (id) ON DELETE CASCADE,
    option_id  BIGINT      NOT NULL REFERENCES options (id) ON DELETE CASCADE,
    voter_id   VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (voting_id, voter_id)
);

CREATE INDEX idx_options_voting ON options (voting_id);
CREATE INDEX idx_votes_option ON votes (option_id);
