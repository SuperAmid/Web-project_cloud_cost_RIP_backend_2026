// Команда seed добавляет в таблицу provider_routers большое количество маршрутизаторов
// (по умолчанию 200 000) для доп. задания «Индексы в БД»: пагинация, индексы, лента в Redis.
//
//	go run ./cmd/seed            — добавить 200 000 записей
//	go run ./cmd/seed -n 150000  — добавить 150 000 записей
//
// Сначала один раз запустите веб-сервис (go run .), чтобы применились миграции и появились пользователи.
package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"provider_routers/internal/config"
	"provider_routers/internal/ds"
)

var (
	segments = []string{"Core", "Backbone", "Metro", "Ring", "Edge", "Access", "Aggregation", "Border", "Campus", "Residence", "District", "Uplink"}
	kinds    = []string{"Router", "Gateway", "Hub", "Node", "Switch-Router"}
	places   = []string{"North", "South", "East", "West", "Central", "Harbor", "River", "Park", "Lake", "Hill"}
	roles    = []string{"маршрутизатор ядра сети", "маршрутизатор кольцевой сети", "агрегирующий маршрутизатор района", "пограничный маршрутизатор", "домовой маршрутизатор жилого комплекса"}
	images   = []string{"provider_routers/core.svg", "provider_routers/ring.svg", "provider_routers/residential.svg"}
	videos   = []string{"videos/core-loop.mp4", "videos/ring-loop.mp4", "videos/residential-loop.mp4"}
)

const batchSize = 2000

func main() {
	count := flag.Int("n", 200000, "сколько маршрутизаторов добавить")
	flag.Parse()

	cfg := config.FromEnv()
	db, err := gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatal(err)
	}
	var users []ds.ProviderRouterUser
	if err := db.Find(&users).Error; err != nil || len(users) == 0 {
		log.Fatal("пользователей нет: сначала запустите веб-сервис (go run .), чтобы применились миграции")
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	started := time.Now()
	batch := make([]ds.ProviderRouter, 0, batchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := db.Omit(clause.Associations).Create(&batch).Error; err != nil {
			log.Fatalf("вставка: %v", err)
		}
		batch = batch[:0]
	}
	for i := 0; i < *count; i++ {
		batch = append(batch, newProviderRouter(rng, users))
		if len(batch) == batchSize {
			flush()
		}
		if (i+1)%20000 == 0 {
			log.Printf("добавлено %d из %d", i+1, *count)
		}
	}
	flush()
	// свежая статистика для планировщика: иначе он не знает о новых строках
	if err := db.Exec("ANALYZE provider_routers").Error; err != nil {
		log.Fatal(err)
	}
	var total int64
	db.Model(&ds.ProviderRouter{}).Count(&total)
	log.Printf("готово: добавлено %d за %s, всего в provider_routers %d записей", *count, time.Since(started).Round(time.Second), total)
}

// newProviderRouter — случайный опубликованный (97 %) или удалённый (3 %) маршрутизатор.
// Пропускная способность — от 100 до 100 000 Мбит/с с шагом 100: фильтр «от 99 000» отбирает около 1 % строк.
func newProviderRouter(rng *rand.Rand, users []ds.ProviderRouterUser) ds.ProviderRouter {
	bandwidth := (rng.Intn(1000) + 1) * 100
	cost := (rng.Intn(980) + 20) * 1000
	place, segment, kind := places[rng.Intn(len(places))], segments[rng.Intn(len(segments))], kinds[rng.Intn(len(kinds))]
	description := fmt.Sprintf("%s %s: %s, пропускная способность %d Мбит/с.", place, segment, roles[rng.Intn(len(roles))], bandwidth)
	created := time.Now().Add(-time.Duration(rng.Intn(3*365*24)) * time.Hour)
	published := created.Add(time.Duration(rng.Intn(72)) * time.Hour)
	status := ds.ProviderRouterStatusPublished
	if rng.Intn(100) < 3 {
		status = ds.ProviderRouterStatusDeleted
	}
	media := rng.Intn(len(images))
	return ds.ProviderRouter{
		Name:          fmt.Sprintf("%s %s %s %d", place, segment, kind, rng.Intn(900000)+100000),
		Description:   &description,
		Status:        status,
		ImageKey:      images[media],
		VideoKey:      videos[media],
		BandwidthMbps: &bandwidth,
		CostRub:       &cost,
		CreatedAt:     created,
		PublishedAt:   &published,
		CreatedByID:   users[rng.Intn(len(users))].ID,
	}
}
