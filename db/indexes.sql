-- Доп. задание «Индексы в БД». Выполнять в Adminer (http://localhost:8081, PostgreSQL,
-- сервер postgres, пользователь provider_routers_user, пароль provider_routers_password).
-- Перед этим: go run ./cmd/seed — в provider_routers 200 000+ записей.
--
-- Плитка фильтрует опубликованные маршрутизаторы по минимальной пропускной способности:
--   SELECT count(*) FROM provider_routers WHERE status = 'published' AND bandwidth_mbps >= ?;
--   SELECT * FROM provider_routers WHERE status = 'published' AND bandwidth_mbps >= ? ORDER BY id LIMIT 12 OFFSET ?;
-- Индекс строится по столбцам этого фильтра: status, bandwidth_mbps.

-- 1. БЕЗ индекса: удалить индекс и посмотреть план и время (Seq Scan по всей таблице)
DROP INDEX IF EXISTS provider_routers_status_bandwidth_idx;
EXPLAIN ANALYZE SELECT count(*) FROM provider_routers WHERE status = 'published' AND bandwidth_mbps >= 99000;

-- 2. С индексом: создать индекс и выполнить тот же запрос (Index Only Scan / Bitmap Index Scan)
CREATE INDEX provider_routers_status_bandwidth_idx ON provider_routers (status, bandwidth_mbps);
EXPLAIN ANALYZE SELECT count(*) FROM provider_routers WHERE status = 'published' AND bandwidth_mbps >= 99000;

-- Страница плитки с тем же фильтром (так её выполняет веб-сервис через GORM)
EXPLAIN ANALYZE SELECT * FROM provider_routers WHERE status = 'published' AND bandwidth_mbps >= 99000 ORDER BY id LIMIT 12 OFFSET 0;

-- Какие индексы есть у таблицы
SELECT indexname, indexdef FROM pg_indexes WHERE tablename = 'provider_routers';
