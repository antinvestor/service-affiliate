// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package business

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/pitabwire/frame/v3"
	fconfig "github.com/pitabwire/frame/v3/config"
	"github.com/pitabwire/frame/v3/datastore"
	"github.com/pitabwire/util"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/antinvestor/service-affiliate/apps/default/config"
	"github.com/antinvestor/service-affiliate/apps/default/service/models"
	"github.com/antinvestor/service-affiliate/apps/default/service/repository"
)

type EngineSuite struct {
	suite.Suite
	ctx    context.Context
	stop   func()
	engine *Engine
	clock  time.Time
}

func TestEngineSuite(t *testing.T) {
	suite.Run(t, new(EngineSuite))
}

func (s *EngineSuite) SetupSuite() {
	dsn := s.postgresDSN()

	cfg, err := fconfig.FromEnv[config.AffiliateConfig]()
	if err != nil {
		cfg = config.AffiliateConfig{}
	}
	cfg.ServerPort = ""
	cfg.DatabasePrimaryURL = []string{dsn}
	cfg.DatabaseReplicaURL = []string{}
	cfg.AuthorizationMode = fconfig.AuthorizationModeDisabled

	ctx, svc := frame.NewServiceWithContext(context.Background(),
		frame.WithName("affiliate-test"), frame.WithConfig(&cfg), frame.WithDatastore())
	s.ctx = ctx
	s.stop = func() { svc.Stop(ctx) }
	mgr := svc.DatastoreManager()
	pool := mgr.GetPool(ctx, datastore.DefaultPoolName)
	require.NotNil(s.T(), pool)
	require.NoError(s.T(), mgr.Migrate(ctx, pool, "../../migrations/0001", models.All()...))
	s.clock = time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	s.engine = &Engine{
		Store:   repository.NewStore(pool),
		Now:     func() time.Time { return s.clock },
		Holds:   Holds{Card: 30, MobileMoney: 7, Bank: 7, Bounty: 14},
		HMACKey: []byte("test-hmac"),
	}
}

// postgresDSN uses a local server when one is already listening, and a
// Postgres container otherwise. CI runners have Docker and no local server.
func (s *EngineSuite) postgresDSN() string {
	admin := os.Getenv("TEST_DATABASE_URL")
	if admin == "" {
		admin = "postgres://affiliate:affiliate@127.0.0.1:5432/affiliate_test?sslmode=disable"
	}
	if pingPostgres(admin) {
		return s.childDatabase(admin)
	}
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("affiliate"),
		postgres.WithUsername("affiliate"),
		postgres.WithPassword("affiliate"),
		postgres.BasicWaitStrategies(),
	)
	require.NoError(s.T(), err)
	s.T().Cleanup(func() { _ = ctr.Terminate(context.Background()) })
	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	require.NoError(s.T(), err)
	return dsn
}

func (s *EngineSuite) childDatabase(admin string) string {
	name := "a" + util.IDString()
	db, err := sql.Open("pgx", admin)
	require.NoError(s.T(), err)
	_, err = db.Exec("CREATE DATABASE " + name)
	require.NoError(s.T(), err)
	s.T().Cleanup(func() {
		_, _ = db.Exec("DROP DATABASE " + name + " WITH (FORCE)")
		_ = db.Close()
	})
	parsed, err := url.Parse(admin)
	require.NoError(s.T(), err)
	parsed.Path = "/" + name
	return parsed.String()
}

func pingPostgres(dsn string) bool {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return false
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return db.PingContext(ctx) == nil
}

func (s *EngineSuite) SetupTest() {
	s.clock = time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
}

func (s *EngineSuite) TearDownSuite() {
	if s.stop != nil {
		s.stop()
	}
}
