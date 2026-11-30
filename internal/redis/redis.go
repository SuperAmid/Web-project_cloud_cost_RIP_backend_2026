// Package redis — клиент Redis для blacklist JWT: после выхода токен
// хранится в Redis до конца срока действия и больше не принимается.
package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Префикс ключей: в одном Redis могут жить данные разных сервисов.
const jwtBlacklistPrefix = "provider_routers:jwt:blacklist:"

type Client struct {
	client *goredis.Client
}

func New(ctx context.Context, addr, password string) (*Client, error) {
	client := goredis.NewClient(&goredis.Options{Addr: addr, Password: password})
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("Redis %s недоступен: %w", addr, err)
	}
	return &Client{client: client}, nil
}

// WriteJWTToBlacklist кладёт токен в blacklist на ttl; значение — email
// пользователя, чтобы в redis-cli было видно, чей это выход.
func (c *Client) WriteJWTToBlacklist(ctx context.Context, token, email string, ttl time.Duration) error {
	return c.client.Set(ctx, jwtBlacklistPrefix+token, email, ttl).Err()
}

// IsJWTBlacklisted — true, если пользователь уже вышел с этим токеном.
func (c *Client) IsJWTBlacklisted(ctx context.Context, token string) (bool, error) {
	err := c.client.Get(ctx, jwtBlacklistPrefix+token).Err()
	if errors.Is(err, goredis.Nil) {
		return false, nil
	}
	return err == nil, err
}

// ---------- лента сессии (доп. задание «Индексы в БД») ----------

// Лента гостя (и пользователя) хранится в Redis: список из 100 случайных неповторяющихся
// id маршрутизаторов на сессию, порядковый номер карточки — индекс в списке (с 1).
//
//	provider_routers:feed:<session>        — LIST id (RPUSH), посмотреть: LRANGE … 0 -1
//	provider_routers:feed:<session>:batch  — номер набора (1, 2, …)
const feedPrefix = "provider_routers:feed:"

// SaveFeed заменяет набор сессии: удаляет старый список и записывает новые id.
func (c *Client) SaveFeed(ctx context.Context, session string, ids []uint, batch int, ttl time.Duration) error {
	key := feedPrefix + session
	values := make([]any, len(ids))
	for i, id := range ids {
		values[i] = id
	}
	pipe := c.client.TxPipeline()
	pipe.Del(ctx, key)
	if len(values) > 0 {
		pipe.RPush(ctx, key, values...)
	}
	pipe.Set(ctx, key+":batch", batch, ttl)
	pipe.Expire(ctx, key, ttl)
	_, err := pipe.Exec(ctx)
	return err
}

// FeedID — id карточки с порядковым номером position (1..size), размер набора и номер набора.
// size = 0 — набора нет (сессия не создана или истекла).
func (c *Client) FeedID(ctx context.Context, session string, position int) (uint, int, int, error) {
	key := feedPrefix + session
	size, err := c.client.LLen(ctx, key).Result()
	if err != nil || size == 0 {
		return 0, 0, 0, err
	}
	batch, err := c.client.Get(ctx, key+":batch").Int()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return 0, 0, 0, err
	}
	if position < 1 || int64(position) > size {
		return 0, int(size), batch, nil
	}
	id, err := c.client.LIndex(ctx, key, int64(position-1)).Uint64()
	if err != nil {
		return 0, 0, 0, err
	}
	return uint(id), int(size), batch, nil
}
