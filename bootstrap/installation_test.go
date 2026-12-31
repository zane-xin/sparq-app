package bootstrap_test

import (
	"cmp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zane-xin/sparq-app/bootstrap"
	"github.com/zane-xin/sparq-platform"
	"github.com/zane-xin/sparq-platform/installation"
	"github.com/zane-xin/sparq/config"
	"github.com/zane-xin/sparq/db"
)

type installStorageCase struct {
	name, events, queueDriver string
	outbox, deliveries        bool
}

// 使用默认壳的运行配置，确保向导、重新加载和迁移始终访问同一个实例。
func TestInstallAndMigrateWithCustomPrefix(t *testing.T) {
	for _, tc := range []installStorageCase{
		{name: "default"},
		{name: "redis", events: "driver: redis"},
		{name: "redis+outbox", events: "driver: redis\n  outbox: true", outbox: true},
		{name: "database", events: "driver: database", outbox: true, deliveries: true},
		{name: "database-queue", queueDriver: "database"},
		{name: "database-events+redis-queue", events: "driver: database", queueDriver: "redis", outbox: true, deliveries: true},
		{name: "database-events+database-queue", events: "driver: database", queueDriver: "database", outbox: true, deliveries: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkInstallAndMigrate(t, tc)
		})
	}
}

func checkInstallAndMigrate(t *testing.T, tc installStorageCase) {
	t.Helper()
	root := t.TempDir()
	appPath := filepath.Join(root, "config", "app.yaml")
	if err := os.MkdirAll(filepath.Dir(appPath), 0755); err != nil {
		t.Fatal(err)
	}
	base, err := os.ReadFile(filepath.Join("..", "runtime", "config", "app.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if tc.events != "" {
		base = append(base, "\nevents:\n  "+tc.events+"\n"...)
	}
	if tc.queueDriver != "" {
		base = append(base, "\nqueues:\n  driver: "+tc.queueDriver+"\n"...)
	}
	if err := os.WriteFile(appPath, base, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("APP_KEY=\n"), 0600); err != nil {
		t.Fatal(err)
	}
	options := bootstrap.Options().Config
	options.Root, options.AppPath = root, appPath
	options.LookupEnv = func(string) (string, bool) { return "", false }
	options = platform.ConfigSources(options)
	cfg, err := config.LoadWithOptions(options)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Log.File.Daily || cfg.Log.File.Dir != "storage/logs" || cfg.Log.File.Name != "app" {
		t.Fatal("unexpected log rotation or path in default shell")
	}
	if cfg.Database.Default != "install" || len(cfg.Database.Connections) != 1 {
		t.Fatal("expected only the install connection in the default configuration")
	}
	if want := cmp.Or(tc.queueDriver, "local"); cfg.Queues.Driver != want {
		t.Fatalf("安装前队列驱动为 %q，预期 %q", cfg.Queues.Driver, want)
	}
	plan, err := installation.New(platform.DefaultInstallation())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := plan.HTTP(installation.HTTPOptions{Config: cfg, AppPath: appPath})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/__install__/stream", strings.NewReader(`{
		"app_url":"https://example.test","admin_path":"admin","prefix":"shop_",
		"database":{"driver":"sqlite","sqlite":"shop"},"initial_admin":"owner",
		"password":"test-password","password_confirmation":"test-password"
	}`))
	req.Header.Set("X-Sparq-Install-Token", endpoint.Token)
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	endpoint.Handler.ServeHTTP(response, req)
	if _, err := os.Stat(filepath.Join(root, "storage", "installed")); err != nil {
		t.Fatalf("installation marker: %v, response: %s", err, response.Body)
	}
	loaded, err := config.LoadWithOptions(options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(loaded.App.Key, "base64:") || loaded.Database.Connections["install"].Prefix != "shop_" {
		t.Fatal("missing app key or custom prefix after reload")
	}
	if loaded.Queues.Driver != cfg.Queues.Driver || loaded.Events.Driver != cfg.Events.Driver || loaded.Events.Outbox != cfg.Events.Outbox {
		t.Fatalf("重载后队列驱动为 %q，事件驱动为 %q，发件箱开关为 %t", loaded.Queues.Driver, loaded.Events.Driver, loaded.Events.Outbox)
	}
	if ready, err := plan.EnsureInstalled(t.Context(), loaded, appPath); err != nil || !ready {
		t.Fatalf("restart after installation: ready=%v err=%v", ready, err)
	}
	settings, err := config.DatabaseConfig(loaded)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := db.OpenManager(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	conn, err := db.Use(manager, "")
	if err != nil {
		t.Fatal(err)
	}
	checkStorageTables := func() {
		t.Helper()
		for name, want := range map[string]bool{
			"shop_event_outbox":     tc.outbox,
			"shop_event_deliveries": tc.deliveries,
			"shop_queue_messages":   tc.queueDriver == "database",
			"queue_messages":        false,
		} {
			if got, err := conn.Inspector().Physical().HasTable(t.Context(), name); err != nil || got != want {
				t.Errorf("%s exists = %v, want %v, error = %v", name, got, want, err)
			}
		}
	}
	checkStorageTables()
	if err := plan.Migrate(t.Context(), manager, loaded); err != nil {
		t.Fatal(err)
	}
	checkStorageTables()
	if ok, err := conn.Inspector().Physical().HasTable(t.Context(), "shop_admin_users"); err != nil || !ok {
		t.Fatalf("prefixed account table exists = %v, error = %v", ok, err)
	}
	if count, err := conn.Table("admin_users").Where("username", "owner").Count(t.Context()); err != nil || count != 1 {
		t.Fatalf("administrator count after migration = %d, error = %v", count, err)
	}
}

func TestExampleConfigKeepsQueueLocalAndIncludesOptionalConnections(t *testing.T) {
	path, err := filepath.Abs(filepath.Join("..", "runtime", "config", "app.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadWithOptions(platform.ConfigSources(config.Options{Root: t.TempDir(), AppPath: path, LookupEnv: func(string) (string, bool) { return "", false }}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Connections["reporting"].Options["timeout"] != "5s" {
		t.Fatal("missing example reporting connection")
	}
	if cfg.Queues.Driver != "local" || cfg.Queues.Redis.Connection != "default" || cfg.Queues.Redis.Prefix != "sparq:queues" {
		t.Fatalf("示例队列配置与内置驱动不一致，得到 %+v", cfg.Queues)
	}
}
