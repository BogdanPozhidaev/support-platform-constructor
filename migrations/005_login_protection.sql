BEGIN;
CREATE TABLE support.auth_failures(
 account uuid PRIMARY KEY REFERENCES support.accounts ON DELETE CASCADE,
 failures int NOT NULL CHECK(failures>0), last_at timestamptz NOT NULL DEFAULT now(),
 locked_until timestamptz NOT NULL DEFAULT now()
);
GRANT SELECT,INSERT,UPDATE,DELETE ON support.auth_failures TO support_app;
INSERT INTO support.schema_version VALUES(5);
COMMIT;
