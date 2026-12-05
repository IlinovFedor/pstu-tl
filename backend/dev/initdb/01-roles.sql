-- Роли и база для разработки (backend/compose.yml). Миграции катит migrator, сервер работает от service
CREATE ROLE migrator LOGIN PASSWORD 'migrator';
CREATE ROLE service LOGIN PASSWORD 'service';
CREATE DATABASE pstu OWNER migrator;
