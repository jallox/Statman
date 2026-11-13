-- +goose Up
INSERT INTO roles (name, permissions, is_system) VALUES
  ('owner',  ARRAY['*'], true),
  ('admin',  ARRAY[
     'monitor:read','monitor:write','group:read','group:write','result:read',
     'statuspage:read','statuspage:write','user:read','user:write','role:read',
     'audit:read','settings:read','settings:write','incident:read','incident:write',
     'maintenance:read','maintenance:write'], true),
  ('editor', ARRAY[
     'monitor:read','monitor:write','group:read','group:write','result:read',
     'statuspage:read','statuspage:write','incident:read','incident:write',
     'maintenance:read','maintenance:write'], true),
  ('viewer', ARRAY[
     'monitor:read','group:read','result:read','statuspage:read',
     'incident:read','maintenance:read'], true)
ON CONFLICT (name) DO NOTHING;

-- +goose Down
DELETE FROM roles WHERE name IN ('owner','admin','editor','viewer') AND is_system;
