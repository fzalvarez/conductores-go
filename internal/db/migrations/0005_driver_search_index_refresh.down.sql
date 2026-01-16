-- 0005_driver_search_index_refresh.down.sql

DROP TRIGGER IF EXISTS trg_refresh_search_from_profile ON driver_profile;
DROP TRIGGER IF EXISTS trg_refresh_search_from_drivers ON drivers;

DROP FUNCTION IF EXISTS trg_refresh_search_from_profile();
DROP FUNCTION IF EXISTS trg_refresh_search_from_drivers();
DROP FUNCTION IF EXISTS refresh_driver_search_index(uuid);
