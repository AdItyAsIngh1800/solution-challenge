-- Fixture data the e2e test depends on. Apply once the API has run its
-- schema migrations (which create the tables this script INSERTs into).

INSERT INTO users (id, clerk_id, email, role)
VALUES ('00000000-0000-0000-0000-000000000001', 'user_e2e', 'e2e@example.com', 'admin')
ON CONFLICT (clerk_id) DO NOTHING;

INSERT INTO pipelines (id, user_id, name)
VALUES ('00000000-0000-0000-0000-0000000000a1',
        '00000000-0000-0000-0000-000000000001',
        'pipe_e2e')
ON CONFLICT (id) DO NOTHING;

-- Disparate-impact rule on gender. The test sends a payload where the
-- ratio (0.40 / 0.90 = 0.44) trips the 0.80 threshold.
INSERT INTO rules (id, pipeline_id, name, metric_type, protected_attribute, threshold, action)
VALUES ('00000000-0000-0000-0000-0000000000b1',
        '00000000-0000-0000-0000-0000000000a1',
        'DI Gender', 'disparate_impact', 'gender', 0.80, 'BLOCK')
ON CONFLICT (id) DO NOTHING;

-- Webhook endpoint pointing at the test's httptest.Server. The test
-- substitutes the URL via an env-templated SQL run rather than a hard-
-- coded value here; this row is a placeholder so the schema is exercised.
INSERT INTO webhook_endpoints (id, pipeline_id, url, secret, active)
VALUES ('00000000-0000-0000-0000-0000000000c1',
        '00000000-0000-0000-0000-0000000000a1',
        'http://host.docker.internal:0/REPLACE',
        'e2e_secret', TRUE)
ON CONFLICT (id) DO NOTHING;
