-- Statmon development seed. Safe to run multiple times after migrations.

INSERT INTO monitor_groups (name, description, sort_order)
SELECT 'Demo', 'Example monitors for local development', 0
WHERE NOT EXISTS (SELECT 1 FROM monitor_groups WHERE name = 'Demo');

INSERT INTO monitors (
    group_id,
    name,
    description,
    type,
    config,
    interval_seconds,
    timeout_ms,
    failure_threshold,
    recovery_threshold,
    enabled,
    tags,
    next_run_at
)
SELECT
    (SELECT id FROM monitor_groups WHERE name = 'Demo' ORDER BY created_at LIMIT 1),
    'Example website',
    'HTTP check against https://example.com',
    'http',
    '{"url":"https://example.com","method":"GET","expected_status":[200]}'::jsonb,
    60,
    10000,
    3,
    1,
    true,
    ARRAY['demo', 'http'],
    now()
WHERE NOT EXISTS (SELECT 1 FROM monitors WHERE name = 'Example website');

INSERT INTO status_pages (name, slug, is_public, config)
VALUES (
    'Demo',
    'demo',
    true,
    '{"title":"Statmon Demo","description":"Demo status page","show_uptime":true,"uptime_days":90}'::jsonb
)
ON CONFLICT (slug) DO NOTHING;

INSERT INTO status_page_components (
    status_page_id,
    name,
    description,
    monitor_id,
    sort_order,
    show_uptime
)
SELECT
    (SELECT id FROM status_pages WHERE slug = 'demo'),
    'Example website',
    'Public example component',
    (SELECT id FROM monitors WHERE name = 'Example website' ORDER BY created_at LIMIT 1),
    0,
    true
WHERE NOT EXISTS (
    SELECT 1
    FROM status_page_components
    WHERE status_page_id = (SELECT id FROM status_pages WHERE slug = 'demo')
      AND name = 'Example website'
);
